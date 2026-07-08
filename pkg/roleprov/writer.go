package roleprov

import (
	"fmt"

	"github.com/ohjonathan/art-center/pkg/adt"
	"github.com/xuri/excelize/v2"
)

// StateToSpec converts a live role state into a desired-state spec (for export/round-trip).
func StateToSpec(st *adt.RoleState) adt.RoleSpec {
	spec := adt.RoleSpec{
		Name:            st.Name,
		Description:     st.Description,
		Type:            st.Type,
		ParentRole:      st.ParentRole,
		GenerateProfile: st.ProfileGenerated,
		Transactions:    st.Transactions,
		FioriApps:       st.FioriApps,
		OrgLevels:       st.OrgLevels,
		Members:         st.Members,
		Users:           st.Users,
	}
	if spec.Type == "" {
		spec.Type = adt.RoleSingle
	}
	return spec
}

// WriteWorkbook writes a populated workbook (roles + detail sheets) to path.
func WriteWorkbook(path string, wb *Workbook) error {
	f := excelize.NewFile()
	defer f.Close()

	sheets := []string{sheetRoles, sheetTransactions, sheetFioriApps, sheetComposites, sheetOrgLevels, sheetUsers}
	for _, name := range sheets {
		if _, err := f.NewSheet(name); err != nil {
			return err
		}
	}

	setHeader(f, sheetRoles, "Role", "Description", "Type", "ParentRole", "Transport", "GenerateProfile")
	setHeader(f, sheetTransactions, "Role", "TCode", "Description")
	setHeader(f, sheetFioriApps, "Role", "AppType", "AppId", "RequiredServices", "Description")
	setHeader(f, sheetComposites, "CompositeRole", "MemberRole")
	setHeader(f, sheetOrgLevels, "Role", "OrgField", "ValueFrom", "ValueTo")
	setHeader(f, sheetUsers, "Role", "User", "ValidFrom", "ValidTo")

	rowN := map[string]int{
		sheetRoles: 1, sheetTransactions: 1, sheetFioriApps: 1,
		sheetComposites: 1, sheetOrgLevels: 1, sheetUsers: 1,
	}
	next := func(sheet string) int { rowN[sheet]++; return rowN[sheet] }

	for _, r := range wb.Roles {
		gp := "No"
		if r.GenerateProfile {
			gp = "Yes"
		}
		writeRow(f, sheetRoles, next(sheetRoles), r.Name, r.Description, string(r.Type), r.ParentRole, r.Transport, gp)
		for _, t := range r.Transactions {
			writeRow(f, sheetTransactions, next(sheetTransactions), r.Name, t.TCode, t.Description)
		}
		for _, a := range r.FioriApps {
			writeRow(f, sheetFioriApps, next(sheetFioriApps), r.Name, string(a.AppType), a.AppID, joinSemis(a.RequiredServices), a.Description)
		}
		for _, m := range r.Members {
			writeRow(f, sheetComposites, next(sheetComposites), r.Name, m)
		}
		for _, o := range r.OrgLevels {
			writeRow(f, sheetOrgLevels, next(sheetOrgLevels), r.Name, o.Field, o.ValueFrom, o.ValueTo)
		}
		for _, u := range r.Users {
			writeRow(f, sheetUsers, next(sheetUsers), r.Name, u.User, u.ValidFrom, u.ValidTo)
		}
	}

	if idx, err := f.GetSheetIndex(sheetRoles); err == nil && idx >= 0 {
		f.SetActiveSheet(idx)
	}
	_ = f.DeleteSheet("Sheet1")

	if err := f.SaveAs(path); err != nil {
		return fmt.Errorf("save workbook: %w", err)
	}
	return nil
}

func setHeader(f *excelize.File, sheet string, headers ...string) {
	row := make([]any, len(headers))
	for i, h := range headers {
		row[i] = h
	}
	_ = f.SetSheetRow(sheet, "A1", &row)
}

func writeRow(f *excelize.File, sheet string, rowNum int, values ...string) {
	row := make([]any, len(values))
	for i, v := range values {
		row[i] = v
	}
	cell, _ := excelize.CoordinatesToCellName(1, rowNum)
	_ = f.SetSheetRow(sheet, cell, &row)
}

func joinSemis(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += ";"
		}
		out += v
	}
	return out
}
