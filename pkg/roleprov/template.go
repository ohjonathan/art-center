package roleprov

import (
	"fmt"

	"github.com/xuri/excelize/v2"
)

// sheetSpec describes one sheet's header + example rows for the starter template.
type sheetSpec struct {
	name    string
	headers []string
	rows    [][]any
}

// templateSheets defines the starter workbook (with synthetic ZDEMO_* examples).
func templateSheets() []sheetSpec {
	return []sheetSpec{
		{
			name:    sheetRoles,
			headers: []string{"Role", "Description", "Type", "ParentRole", "Transport", "GenerateProfile"},
			rows: [][]any{
				{"ZDEMO_SALES_CLERK", "Sales clerk (single)", "Single", "", "", "Yes"},
				{"ZDEMO_SALES_DE", "Sales clerk - Germany (derived)", "Derived", "ZDEMO_SALES_CLERK", "", "Yes"},
				{"ZDEMO_SALES_ALL", "Sales composite", "Composite", "", "", "No"},
				{"# rows starting with # are comments", "", "", "", "", ""},
			},
		},
		{
			name:    sheetTransactions,
			headers: []string{"Role", "TCode", "Description"},
			rows: [][]any{
				{"ZDEMO_SALES_CLERK", "VA01", "Create sales order"},
				{"ZDEMO_SALES_CLERK", "VA02", "Change sales order"},
				{"ZDEMO_SALES_CLERK", "VA03", "Display sales order"},
			},
		},
		{
			name:    sheetFioriApps,
			headers: []string{"Role", "AppType", "AppId", "RequiredServices", "Description"},
			rows: [][]any{
				{"ZDEMO_SALES_CLERK", "Catalog", "ZDEMO_BC_SALES", "", "Sales business catalog"},
				{"ZDEMO_SALES_CLERK", "TargetMapping", "SalesOrder-create", "API_SALES_ORDER_SRV", "Create sales order app"},
			},
		},
		{
			name:    sheetComposites,
			headers: []string{"CompositeRole", "MemberRole"},
			rows: [][]any{
				{"ZDEMO_SALES_ALL", "ZDEMO_SALES_CLERK"},
				{"ZDEMO_SALES_ALL", "ZDEMO_SALES_DE"},
			},
		},
		{
			name:    sheetOrgLevels,
			headers: []string{"Role", "OrgField", "ValueFrom", "ValueTo"},
			rows: [][]any{
				{"ZDEMO_SALES_DE", "VKORG", "1000", ""},
				{"ZDEMO_SALES_DE", "VTWEG", "10", ""},
			},
		},
		{
			name:    sheetUsers,
			headers: []string{"Role", "User", "ValidFrom", "ValidTo"},
			rows: [][]any{
				{"ZDEMO_SALES_CLERK", "TESTUSER", "", ""},
			},
		},
	}
}

// instructionsRows returns the documentation rows for the Instructions sheet.
func instructionsRows() [][]any {
	return [][]any{
		{"vsp role provisioning workbook"},
		{""},
		{"Conventions:"},
		{"  - The first non-empty row of each sheet is the header (case-insensitive; spaces/underscores ignored)."},
		{"  - Unknown columns are ignored. Blank cells mean 'not set / inherit'."},
		{"  - A row whose first cell starts with # is a comment and is skipped."},
		{"  - Booleans accept Yes/No/X/true/false. Lists are semicolon-separated."},
		{"  - Technical names are uppercased automatically."},
		{""},
		{"Sheet: Roles"},
		{"  Role            technical role name (e.g. ZDEMO_SALES_CLERK)"},
		{"  Description     role description"},
		{"  Type            Single | Composite | Derived (default Single)"},
		{"  ParentRole      required for Derived"},
		{"  Transport       optional; blank uses the configured default"},
		{"  GenerateProfile Yes/No (default Yes)"},
		{""},
		{"Sheet: Transactions   Role | TCode | Description"},
		{"Sheet: FioriApps      Role | AppType (Catalog|Group|Space|Page|TargetMapping|Tile) | AppId | RequiredServices (semicolon list -> S_SERVICE) | Description"},
		{"Sheet: Composites     CompositeRole | MemberRole"},
		{"Sheet: OrgLevels      Role | OrgField (VKORG, VTWEG, SPART, BUKRS, WERKS, ...) | ValueFrom | ValueTo"},
		{"Sheet: Users          Role | User | ValidFrom (YYYYMMDD) | ValidTo"},
		{""},
		{"Workflow: 'vsp roles plan <file>' (dry-run diff) then 'vsp roles apply <file> --confirm'."},
	}
}

// GenerateTemplate writes a starter workbook (with an Instructions sheet) to path.
func GenerateTemplate(path string) error {
	f := excelize.NewFile()
	defer f.Close()

	// Instructions first so it becomes the active sheet.
	if _, err := f.NewSheet(sheetInstructions); err != nil {
		return err
	}
	for i, row := range instructionsRows() {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := f.SetSheetRow(sheetInstructions, cell, &row); err != nil {
			return err
		}
	}

	for _, spec := range templateSheets() {
		if _, err := f.NewSheet(spec.name); err != nil {
			return err
		}
		header := make([]any, len(spec.headers))
		for i, h := range spec.headers {
			header[i] = h
		}
		if err := f.SetSheetRow(spec.name, "A1", &header); err != nil {
			return err
		}
		for i, row := range spec.rows {
			cell, _ := excelize.CoordinatesToCellName(1, i+2)
			r := row
			if err := f.SetSheetRow(spec.name, cell, &r); err != nil {
				return err
			}
		}
	}

	// Remove the default sheet and make Instructions active.
	if idx, err := f.GetSheetIndex(sheetInstructions); err == nil && idx >= 0 {
		f.SetActiveSheet(idx)
	}
	_ = f.DeleteSheet("Sheet1")

	if err := f.SaveAs(path); err != nil {
		return fmt.Errorf("save template: %w", err)
	}
	return nil
}
