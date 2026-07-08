package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/ohjonathan/art-center/pkg/adt"
	"github.com/spf13/cobra"
)

func init() {
	callCmd.Flags().String("params", "", "Function parameters as JSON (or @file.json)")
	callCmd.Flags().StringToString("arg", nil, "Scalar parameter KEY=VALUE (repeatable)")

	traceCmd.Flags().String("params", "", "Function parameters as JSON (or @file.json)")
	traceCmd.Flags().Bool("simulate", false, "Roll back instead of persisting")
	traceCmd.Flags().Bool("abap", false, "Also capture the ABAP call-tree trace (best-effort)")

	observeCmd.Flags().String("params", "", "Function parameters as JSON (or @file.json)")
	observeCmd.Flags().Bool("simulate", true, "Observe without persisting (default true)")
	observeCmd.Flags().String("lens", "auto", "Findings lens: auto, partner, none")
	observeCmd.Flags().String("format", "text", "Output format: text, json, mermaid")

	rootCmd.AddCommand(callCmd)
	rootCmd.AddCommand(traceCmd)
	rootCmd.AddCommand(observeCmd)
}

var callCmd = &cobra.Command{
	Use:   "call <FUNCTION>",
	Short: "Call an FM/BAPI with structured parameters (ZADT_VSP)",
	Long: `Call any function module or BAPI with structured (nested) parameters.

Examples:
  vsp -s a4h call RFC_SYSTEM_INFO
  vsp -s a4h call BAPI_USER_GET_DETAIL --arg USERNAME=TESTUSER
  vsp -s a4h call BAPI_SALESORDER_CREATEFROMDAT2 --params @order.json`,
	Args: cobra.ExactArgs(1),
	RunE: runCall,
}

var traceCmd = &cobra.Command{
	Use:   "trace <FUNCTION>",
	Short: "Call an FM/BAPI under trace (SQL + optional ABAP call-tree) with before/after snapshots",
	Args:  cobra.ExactArgs(1),
	RunE:  runTrace,
}

var observeCmd = &cobra.Command{
	Use:   "observe <FUNCTION>",
	Short: "Run a process and explain how it behaved (call tree, config reads, data changes, findings)",
	Long: `Observe a standard SAP process: drive an FM/BAPI under trace and report the call
hierarchy, which customizing/config tables drove decisions, and field-level data changes.

Example (ship-to determination, simulated):
  vsp -s a4h observe BAPI_SALESORDER_CREATEFROMDAT2 --params @order.json --lens partner`,
	Args: cobra.ExactArgs(1),
	RunE: runObserve,
}

func runCall(cmd *cobra.Command, args []string) error {
	params, err := resolveSystemParams(cmd)
	if err != nil {
		return err
	}
	fnArgs, err := collectFuncArgs(cmd)
	if err != nil {
		return err
	}
	ctx := context.Background()
	ws, err := connectDebugWS(ctx, params)
	if err != nil {
		return fmt.Errorf("connect ZADT_VSP WebSocket: %w", err)
	}
	defer ws.Close()

	res, err := ws.CallFunction(ctx, strings.ToUpper(args[0]), fnArgs)
	if err != nil {
		return err
	}
	return printJSON(res)
}

func runTrace(cmd *cobra.Command, args []string) error {
	params, err := resolveSystemParams(cmd)
	if err != nil {
		return err
	}
	fnArgs, err := collectFuncArgs(cmd)
	if err != nil {
		return err
	}
	simulate, _ := cmd.Flags().GetBool("simulate")
	abap, _ := cmd.Flags().GetBool("abap")
	ctx := context.Background()
	ws, err := connectDebugWS(ctx, params)
	if err != nil {
		return fmt.Errorf("connect ZADT_VSP WebSocket: %w", err)
	}
	defer ws.Close()

	res, err := ws.CallTraced(ctx, adt.CallTracedRequest{
		Function: strings.ToUpper(args[0]),
		Params:   fnArgs,
		SQL:      true,
		ABAP:     abap,
		Simulate: simulate,
	})
	if err != nil {
		return err
	}
	return printJSON(res)
}

func runObserve(cmd *cobra.Command, args []string) error {
	params, err := resolveSystemParams(cmd)
	if err != nil {
		return err
	}
	fnArgs, err := collectFuncArgs(cmd)
	if err != nil {
		return err
	}
	simulate, _ := cmd.Flags().GetBool("simulate")
	lens, _ := cmd.Flags().GetString("lens")
	format, _ := cmd.Flags().GetString("format")
	ctx := context.Background()
	ws, err := connectDebugWS(ctx, params)
	if err != nil {
		return fmt.Errorf("connect ZADT_VSP WebSocket: %w", err)
	}
	defer ws.Close()

	obs, err := adt.ObserveProcess(ctx, ws, adt.ObserveRequest{
		Function: strings.ToUpper(args[0]),
		Params:   fnArgs,
		Simulate: simulate,
		SQL:      true,
		Lens:     lens,
	})
	if err != nil {
		return err
	}
	switch strings.ToLower(format) {
	case "json":
		return printJSON(obs)
	case "mermaid":
		fmt.Println(obs.Mermaid())
	default:
		fmt.Println(obs.Text())
	}
	return nil
}

// collectFuncArgs merges --params JSON with repeated --arg KEY=VALUE scalars.
func collectFuncArgs(cmd *cobra.Command) (map[string]any, error) {
	raw, _ := cmd.Flags().GetString("params")
	fnArgs, err := loadParamsArg(raw)
	if err != nil {
		return nil, err
	}
	if cmd.Flags().Lookup("arg") != nil {
		scalars, _ := cmd.Flags().GetStringToString("arg")
		for k, v := range scalars {
			fnArgs[strings.ToUpper(k)] = v
		}
	}
	return fnArgs, nil
}

func loadParamsArg(s string) (map[string]any, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return map[string]any{}, nil
	}
	var data []byte
	if strings.HasPrefix(s, "@") {
		b, err := os.ReadFile(s[1:])
		if err != nil {
			return nil, err
		}
		data = b
	} else {
		data = []byte(s)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("params must be a JSON object: %w", err)
	}
	return m, nil
}

func connectDebugWS(ctx context.Context, params *systemParams) (*adt.DebugWebSocketClient, error) {
	ws := adt.NewDebugWebSocketClient(params.URL, params.Client, params.User, params.Password, params.Insecure)
	if err := ws.Connect(ctx); err != nil {
		return nil, err
	}
	return ws, nil
}

func printJSON(v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}
