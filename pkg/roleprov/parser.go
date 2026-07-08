package roleprov

import (
	"fmt"
	"strings"

	"github.com/ohjonathan/art-center/pkg/adt"
	"github.com/xuri/excelize/v2"
)

// Sheet names (case-sensitive on write; matched case-insensitively on read).
const (
	sheetRoles        = "Roles"
	sheetTransactions = "Transactions"
	sheetFioriApps    = "FioriApps"
	sheetComposites   = "Composites"
	sheetOrgLevels    = "OrgLevels"
	sheetUsers        = "Users"
	sheetInstructions = "Instructions"
)

// ParseWorkbook reads an .xlsx workbook into a Workbook plus any parse-level issues.
func ParseWorkbook(path string) (*Workbook, []Issue, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("open workbook: %w", err)
	}
	defer f.Close()

	sheets := map[string]string{} // normalized -> actual name
	for _, s := range f.GetSheetList() {
		sheets[strings.ToUpper(strings.TrimSpace(s))] = s
	}

	var issues []Issue
	// Store *adt.RoleSpec (individually allocated) so that appending more roles never
	// invalidates pointers held in byName. wb.Roles is materialized at the end.
	var order []*adt.RoleSpec
	byName := map[string]*adt.RoleSpec{}

	getRole := func(name string) *adt.RoleSpec {
		key := strings.ToUpper(strings.TrimSpace(name))
		if key == "" {
			return nil
		}
		if r, ok := byName[key]; ok {
			return r
		}
		// Auto-create a stub for child rows that reference a role not listed on the Roles sheet.
		r := &adt.RoleSpec{Name: key, Type: adt.RoleSingle, GenerateProfile: true}
		order = append(order, r)
		byName[key] = r
		issues = append(issues, Issue{Role: key, Severity: SeverityWarning, Message: "referenced by a detail sheet but not defined on the Roles sheet; created as a stub Single role"})
		return r
	}

	// --- Roles sheet (defines order + header attributes) ---
	if actual, ok := sheets[strings.ToUpper(sheetRoles)]; ok {
		rows, err := readSheet(f, actual)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			name := strings.ToUpper(strings.TrimSpace(row["ROLE"]))
			if name == "" {
				continue
			}
			if _, exists := byName[name]; exists {
				issues = append(issues, Issue{Role: name, Severity: SeverityError, Message: "duplicate row on Roles sheet"})
				continue
			}
			r := &adt.RoleSpec{
				Name:            name,
				Description:     strings.TrimSpace(row["DESCRIPTION"]),
				Type:            parseRoleType(row["TYPE"]),
				ParentRole:      strings.ToUpper(strings.TrimSpace(row["PARENTROLE"])),
				Transport:       strings.ToUpper(strings.TrimSpace(row["TRANSPORT"])),
				GenerateProfile: parseBool(row["GENERATEPROFILE"], true),
			}
			order = append(order, r)
			byName[name] = r
		}
	} else {
		issues = append(issues, Issue{Severity: SeverityError, Message: "missing required 'Roles' sheet"})
	}

	// --- Transactions ---
	if actual, ok := sheets[strings.ToUpper(sheetTransactions)]; ok {
		rows, err := readSheet(f, actual)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			r := getRole(row["ROLE"])
			tc := strings.ToUpper(strings.TrimSpace(row["TCODE"]))
			if r == nil || tc == "" {
				continue
			}
			r.Transactions = append(r.Transactions, adt.RoleMenuTx{TCode: tc, Description: strings.TrimSpace(row["DESCRIPTION"])})
		}
	}

	// --- FioriApps ---
	if actual, ok := sheets[strings.ToUpper(sheetFioriApps)]; ok {
		rows, err := readSheet(f, actual)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			r := getRole(row["ROLE"])
			id := strings.TrimSpace(row["APPID"])
			if r == nil || id == "" {
				continue
			}
			r.FioriApps = append(r.FioriApps, adt.RoleFioriApp{
				AppType:          parseFioriType(row["APPTYPE"]),
				AppID:            id,
				RequiredServices: splitList(row["REQUIREDSERVICES"]),
				Description:      strings.TrimSpace(row["DESCRIPTION"]),
			})
		}
	}

	// --- Composites ---
	if actual, ok := sheets[strings.ToUpper(sheetComposites)]; ok {
		rows, err := readSheet(f, actual)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			comp := getRoleFor(getRole, row, "COMPOSITEROLE")
			member := strings.ToUpper(strings.TrimSpace(row["MEMBERROLE"]))
			if comp == nil || member == "" {
				continue
			}
			if comp.Type == "" || comp.Type == adt.RoleSingle {
				comp.Type = adt.RoleComposite
			}
			comp.Members = append(comp.Members, member)
		}
	}

	// --- OrgLevels ---
	if actual, ok := sheets[strings.ToUpper(sheetOrgLevels)]; ok {
		rows, err := readSheet(f, actual)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			r := getRole(row["ROLE"])
			field := strings.ToUpper(strings.TrimSpace(row["ORGFIELD"]))
			if r == nil || field == "" {
				continue
			}
			r.OrgLevels = append(r.OrgLevels, adt.RoleOrgLevel{
				Field:     field,
				ValueFrom: strings.TrimSpace(row["VALUEFROM"]),
				ValueTo:   strings.TrimSpace(row["VALUETO"]),
			})
		}
	}

	// --- Users ---
	if actual, ok := sheets[strings.ToUpper(sheetUsers)]; ok {
		rows, err := readSheet(f, actual)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			r := getRole(row["ROLE"])
			user := strings.ToUpper(strings.TrimSpace(row["USER"]))
			if r == nil || user == "" {
				continue
			}
			r.Users = append(r.Users, adt.RoleUserAssign{
				User:      user,
				ValidFrom: strings.TrimSpace(row["VALIDFROM"]),
				ValidTo:   strings.TrimSpace(row["VALIDTO"]),
			})
		}
	}

	wb := &Workbook{Roles: make([]adt.RoleSpec, len(order))}
	for i, p := range order {
		wb.Roles[i] = *p
	}
	return wb, issues, nil
}

func getRoleFor(getRole func(string) *adt.RoleSpec, row map[string]string, key string) *adt.RoleSpec {
	return getRole(row[key])
}

// readSheet returns the data rows of a sheet as maps of normalized-header -> cell value.
// The first non-empty row is treated as the header. Rows whose first cell begins with '#'
// are treated as comments and skipped.
func readSheet(f *excelize.File, sheet string) ([]map[string]string, error) {
	raw, err := f.GetRows(sheet)
	if err != nil {
		return nil, fmt.Errorf("read sheet %s: %w", sheet, err)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	// Locate header row (first non-empty).
	headerIdx := -1
	for i, row := range raw {
		if rowHasContent(row) {
			headerIdx = i
			break
		}
	}
	if headerIdx < 0 {
		return nil, nil
	}
	header := raw[headerIdx]
	norm := make([]string, len(header))
	for i, h := range header {
		norm[i] = normalizeHeader(h)
	}

	var out []map[string]string
	for _, row := range raw[headerIdx+1:] {
		if !rowHasContent(row) {
			continue
		}
		if len(row) > 0 && strings.HasPrefix(strings.TrimSpace(row[0]), "#") {
			continue
		}
		m := make(map[string]string, len(norm))
		for i, key := range norm {
			if key == "" {
				continue
			}
			if i < len(row) {
				m[key] = row[i]
			} else {
				m[key] = ""
			}
		}
		out = append(out, m)
	}
	return out, nil
}

func rowHasContent(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return true
		}
	}
	return false
}

func normalizeHeader(h string) string {
	h = strings.ToUpper(strings.TrimSpace(h))
	h = strings.ReplaceAll(h, " ", "")
	h = strings.ReplaceAll(h, "_", "")
	return h
}

func parseRoleType(v string) adt.RoleType {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case "COMPOSITE":
		return adt.RoleComposite
	case "DERIVED":
		return adt.RoleDerived
	case "SINGLE":
		return adt.RoleSingle
	case "":
		return ""
	default:
		return adt.RoleType(strings.TrimSpace(v))
	}
}

func parseFioriType(v string) adt.FioriAppType {
	switch strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(v), " ", "")) {
	case "CATALOG":
		return adt.FioriCatalog
	case "GROUP":
		return adt.FioriGroup
	case "SPACE":
		return adt.FioriSpace
	case "PAGE":
		return adt.FioriPage
	case "TARGETMAPPING":
		return adt.FioriTargetMapping
	case "TILE":
		return adt.FioriTile
	default:
		return adt.FioriAppType(strings.TrimSpace(v))
	}
}

func parseBool(v string, def bool) bool {
	s := strings.ToUpper(strings.TrimSpace(v))
	if s == "" {
		return def
	}
	switch s {
	case "YES", "Y", "X", "TRUE", "1":
		return true
	case "NO", "N", "FALSE", "0":
		return false
	default:
		return def
	}
}

func splitList(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ";")
	var out []string
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
