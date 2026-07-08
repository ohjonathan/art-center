package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/ohjonathan/art-center/pkg/adt"
	"github.com/ohjonathan/art-center/pkg/roleprov"
	"github.com/spf13/cobra"
)

func init() {
	rolesTemplateCmd.Flags().StringP("output", "o", "roles.xlsx", "Output .xlsx path")
	rolesExportCmd.Flags().StringP("output", "o", "roles.xlsx", "Output .xlsx path")
	rolesApplyCmd.Flags().Bool("confirm", false, "Required to actually apply changes")
	rolesApplyCmd.Flags().String("transport", "", "Default transport for roles without one")
	rolesApplyCmd.Flags().Bool("skip-users", false, "Skip user assignment")
	rolesApplyCmd.Flags().Bool("skip-profile", false, "Skip authorization profile generation")

	rolesCmd.AddCommand(rolesTemplateCmd)
	rolesCmd.AddCommand(rolesPlanCmd)
	rolesCmd.AddCommand(rolesApplyCmd)
	rolesCmd.AddCommand(rolesExportCmd)
	rootCmd.AddCommand(rolesCmd)
}

var rolesCmd = &cobra.Command{
	Use:   "roles",
	Short: "Excel-driven PFCG role provisioning",
	Long: `Create and maintain PFCG roles from an Excel workbook.

  vsp roles template -o roles.xlsx        # write a starter workbook (offline)
  vsp -s a4h roles plan roles.xlsx        # dry-run diff against the live system
  vsp -s a4h roles apply roles.xlsx --confirm
  vsp -s a4h roles export ZDEMO_ROLE -o out.xlsx`,
	RunE: func(cmd *cobra.Command, args []string) error { return cmd.Help() },
}

var rolesTemplateCmd = &cobra.Command{
	Use:   "template",
	Short: "Write a starter role-provisioning workbook (offline)",
	RunE: func(cmd *cobra.Command, args []string) error {
		out, _ := cmd.Flags().GetString("output")
		if err := roleprov.GenerateTemplate(out); err != nil {
			return err
		}
		fmt.Printf("Wrote role provisioning template to %s\n", out)
		return nil
	},
}

var rolesPlanCmd = &cobra.Command{
	Use:   "plan <workbook.xlsx>",
	Short: "Dry-run: diff the workbook against live roles",
	Args:  cobra.ExactArgs(1),
	RunE:  runRolesPlan,
}

var rolesApplyCmd = &cobra.Command{
	Use:   "apply <workbook.xlsx>",
	Short: "Apply the workbook to the system (requires --confirm)",
	Args:  cobra.ExactArgs(1),
	RunE:  runRolesApply,
}

var rolesExportCmd = &cobra.Command{
	Use:   "export <ROLE>",
	Short: "Export an existing role into a workbook",
	Args:  cobra.ExactArgs(1),
	RunE:  runRolesExport,
}

func runRolesPlan(cmd *cobra.Command, args []string) error {
	wb, issues, err := roleprov.ParseWorkbook(args[0])
	if err != nil {
		return err
	}
	issues = append(issues, roleprov.Validate(wb)...)

	var reader roleprov.RoleReader
	params, perr := resolveSystemParams(cmd)
	if perr == nil {
		if ws, werr := connectDebugWS(context.Background(), params); werr == nil {
			defer ws.Close()
			reader = ws
		}
	}
	plan, err := roleprov.Plan(context.Background(), wb, reader)
	if err != nil {
		return err
	}
	fmt.Print(plan.Text())
	if len(issues) > 0 {
		fmt.Println("\nValidation:")
		for _, i := range issues {
			fmt.Println("  " + i.String())
		}
	}
	if reader == nil {
		fmt.Println("\nNote: no live connection; roles shown as create.")
	}
	return nil
}

func runRolesApply(cmd *cobra.Command, args []string) error {
	confirm, _ := cmd.Flags().GetBool("confirm")
	if !confirm {
		return fmt.Errorf("refusing to apply without --confirm; run 'vsp roles plan %s' first", args[0])
	}
	wb, issues, err := roleprov.ParseWorkbook(args[0])
	if err != nil {
		return err
	}
	issues = append(issues, roleprov.Validate(wb)...)
	if roleprov.HasErrors(issues) {
		fmt.Println("Refusing to apply: workbook has validation errors:")
		for _, i := range issues {
			if i.Severity == roleprov.SeverityError {
				fmt.Println("  " + i.String())
			}
		}
		return fmt.Errorf("validation failed")
	}
	params, err := resolveSystemParams(cmd)
	if err != nil {
		return err
	}
	ws, err := connectDebugWS(context.Background(), params)
	if err != nil {
		return fmt.Errorf("connect ZADT_VSP WebSocket: %w", err)
	}
	defer ws.Close()

	transport, _ := cmd.Flags().GetString("transport")
	skipUsers, _ := cmd.Flags().GetBool("skip-users")
	skipProfile, _ := cmd.Flags().GetBool("skip-profile")
	res, err := roleprov.Apply(context.Background(), wb, ws, roleprov.ApplyOptions{
		Transport:      transport,
		SkipUsers:      skipUsers,
		SkipProfileGen: skipProfile,
	})
	if err != nil {
		return err
	}
	fmt.Print(res.Text())
	return nil
}

func runRolesExport(cmd *cobra.Command, args []string) error {
	out, _ := cmd.Flags().GetString("output")
	params, err := resolveSystemParams(cmd)
	if err != nil {
		return err
	}
	ws, err := connectDebugWS(context.Background(), params)
	if err != nil {
		return fmt.Errorf("connect ZADT_VSP WebSocket: %w", err)
	}
	defer ws.Close()

	st, err := ws.ReadRole(context.Background(), strings.ToUpper(args[0]))
	if err != nil {
		return err
	}
	wb := &roleprov.Workbook{Roles: []adt.RoleSpec{roleprov.StateToSpec(st)}}
	if err := roleprov.WriteWorkbook(out, wb); err != nil {
		return err
	}
	fmt.Printf("Exported role %s to %s\n", strings.ToUpper(args[0]), out)
	return nil
}
