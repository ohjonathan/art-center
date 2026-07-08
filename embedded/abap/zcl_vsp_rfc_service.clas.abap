"! <p class="shorttext synchronized">VSP RFC Service</p>
"! Enables dynamic RFC/BAPI calls via WebSocket with STRUCTURED (nested) parameters.
"! Actions: call, search, getMetadata, ping, moveToPackage, runReport
"! Input params are a JSON object; importing structures, changing params, and input
"! tables are deserialized with /ui2/cl_json and bound into the PARAMETER-TABLE, so
"! complex BAPIs (e.g. BAPI_SALESORDER_CREATEFROMDAT2) can be driven.
CLASS zcl_vsp_rfc_service DEFINITION
  PUBLIC
  FINAL
  CREATE PUBLIC.

  PUBLIC SECTION.
    INTERFACES zif_vsp_service.

  PRIVATE SECTION.
    TYPES:
      BEGIN OF ty_param_info,
        parameter TYPE rs38l_par_,
        kind      TYPE rs38l_kind,
        typ       TYPE string,
        dbfield   TYPE string,
        optional  TYPE rs38l_opti,
      END OF ty_param_info,
      tt_param_info TYPE STANDARD TABLE OF ty_param_info WITH KEY parameter.

    METHODS handle_call
      IMPORTING is_message         TYPE zif_vsp_service=>ty_message
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    METHODS handle_search
      IMPORTING is_message         TYPE zif_vsp_service=>ty_message
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    METHODS handle_get_metadata
      IMPORTING is_message         TYPE zif_vsp_service=>ty_message
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    METHODS handle_ping
      IMPORTING is_message         TYPE zif_vsp_service=>ty_message
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    METHODS handle_move_to_package
      IMPORTING is_message         TYPE zif_vsp_service=>ty_message
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    METHODS handle_run_report
      IMPORTING is_message         TYPE zif_vsp_service=>ty_message
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    METHODS get_func_interface
      IMPORTING iv_function       TYPE rs38l_fnam
      EXPORTING et_import         TYPE tt_param_info
                et_export         TYPE tt_param_info
                et_changing       TYPE tt_param_info
                et_tables         TYPE tt_param_info
      RETURNING VALUE(rv_success) TYPE abap_bool.

    "! Build a data ref for one scalar/structure param (by associated type or dbfield).
    METHODS make_elem_type
      IMPORTING is_param       TYPE ty_param_info
      RETURNING VALUE(ro_type) TYPE REF TO cl_abap_datadescr.

    METHODS extract_param
      IMPORTING iv_params      TYPE string
                iv_name        TYPE string
      RETURNING VALUE(rv_value) TYPE string.

    METHODS escape_json
      IMPORTING iv_string        TYPE string
      RETURNING VALUE(rv_escaped) TYPE string.

    METHODS build_error
      IMPORTING iv_id             TYPE string
                iv_code           TYPE string
                iv_message        TYPE string
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

ENDCLASS.


CLASS zcl_vsp_rfc_service IMPLEMENTATION.

  METHOD zif_vsp_service~get_domain.
    rv_domain = 'rfc'.
  ENDMETHOD.

  METHOD zif_vsp_service~handle_message.
    CASE is_message-action.
      WHEN 'call'.          rs_response = handle_call( is_message ).
      WHEN 'search'.        rs_response = handle_search( is_message ).
      WHEN 'getMetadata'.   rs_response = handle_get_metadata( is_message ).
      WHEN 'ping'.          rs_response = handle_ping( is_message ).
      WHEN 'moveToPackage'. rs_response = handle_move_to_package( is_message ).
      WHEN 'runReport'.     rs_response = handle_run_report( is_message ).
      WHEN OTHERS.
        rs_response = build_error(
          iv_id      = is_message-id
          iv_code    = 'UNKNOWN_ACTION'
          iv_message = 'Action not supported' ).
    ENDCASE.
  ENDMETHOD.

  METHOD zif_vsp_service~on_disconnect.
  ENDMETHOD.

  METHOD handle_call.
    DATA(lv_function) = extract_param( iv_params = is_message-params iv_name = 'function' ).
    IF lv_function IS INITIAL.
      rs_response = build_error( iv_id = is_message-id iv_code = 'MISSING_PARAM' iv_message = 'Parameter function is required' ).
      RETURN.
    ENDIF.
    TRANSLATE lv_function TO UPPER CASE.

    DATA lt_import   TYPE tt_param_info.
    DATA lt_export   TYPE tt_param_info.
    DATA lt_changing TYPE tt_param_info.
    DATA lt_tables   TYPE tt_param_info.

    IF get_func_interface( EXPORTING iv_function = CONV #( lv_function )
                           IMPORTING et_import = lt_import et_export = lt_export
                                     et_changing = lt_changing et_tables = lt_tables ) = abap_false.
      rs_response = build_error( iv_id = is_message-id iv_code = 'FUNC_NOT_FOUND' iv_message = |Function { lv_function } not found| ).
      RETURN.
    ENDIF.

    " Build a dynamic input structure whose components mirror the importing, changing and
    " tables parameters, then deserialize the JSON params into it in one shot.
    DATA lt_comp TYPE cl_abap_structdescr=>component_table.

    LOOP AT lt_import INTO DATA(ls_i).
      DATA(lo_it) = make_elem_type( ls_i ).
      IF lo_it IS BOUND.
        INSERT VALUE #( name = ls_i-parameter type = lo_it ) INTO TABLE lt_comp.
      ENDIF.
    ENDLOOP.
    LOOP AT lt_changing INTO DATA(ls_c).
      DATA(lo_ct) = make_elem_type( ls_c ).
      IF lo_ct IS BOUND.
        INSERT VALUE #( name = ls_c-parameter type = lo_ct ) INTO TABLE lt_comp.
      ENDIF.
    ENDLOOP.
    LOOP AT lt_tables INTO DATA(ls_t).
      DATA(lo_line) = make_elem_type( ls_t ).
      IF lo_line IS BOUND.
        TRY.
            DATA(lo_tab) = cl_abap_tabledescr=>create( p_line_type = lo_line ).
            INSERT VALUE #( name = ls_t-parameter type = lo_tab ) INTO TABLE lt_comp.
          CATCH cx_root.
        ENDTRY.
      ENDIF.
    ENDLOOP.

    DATA lo_inp TYPE REF TO data.
    FIELD-SYMBOLS <ls_input> TYPE any.
    IF lt_comp IS NOT INITIAL.
      TRY.
          DATA(lo_struct) = cl_abap_structdescr=>create( lt_comp ).
          CREATE DATA lo_inp TYPE HANDLE lo_struct.
          ASSIGN lo_inp->* TO <ls_input>.
          " JSON keys are uppercase parameter names; match components case-insensitively.
          /ui2/cl_json=>deserialize(
            EXPORTING json = is_message-params pretty_name = /ui2/cl_json=>pretty_mode-none
            CHANGING  data = <ls_input> ).
        CATCH cx_root INTO DATA(lx_json).
          rs_response = build_error( iv_id = is_message-id iv_code = 'PARAM_ERROR' iv_message = lx_json->get_text( ) ).
          RETURN.
      ENDTRY.
    ENDIF.

    " Bind the PARAMETER-TABLE.
    DATA lt_ptab TYPE abap_func_parmbind_tab.
    DATA lt_etab TYPE abap_func_excpbind_tab.
    DATA ls_ptab TYPE abap_func_parmbind.

    LOOP AT lt_import INTO ls_i.
      ASSIGN COMPONENT ls_i-parameter OF STRUCTURE <ls_input> TO FIELD-SYMBOL(<fs_imp>).
      IF sy-subrc = 0.
        CLEAR ls_ptab.
        GET REFERENCE OF <fs_imp> INTO ls_ptab-value.
        ls_ptab-name = ls_i-parameter.
        ls_ptab-kind = abap_func_exporting.
        INSERT ls_ptab INTO TABLE lt_ptab.
      ENDIF.
    ENDLOOP.
    LOOP AT lt_changing INTO ls_c.
      ASSIGN COMPONENT ls_c-parameter OF STRUCTURE <ls_input> TO FIELD-SYMBOL(<fs_chg>).
      IF sy-subrc = 0.
        CLEAR ls_ptab.
        GET REFERENCE OF <fs_chg> INTO ls_ptab-value.
        ls_ptab-name = ls_c-parameter.
        ls_ptab-kind = abap_func_changing.
        INSERT ls_ptab INTO TABLE lt_ptab.
      ENDIF.
    ENDLOOP.
    LOOP AT lt_tables INTO ls_t.
      ASSIGN COMPONENT ls_t-parameter OF STRUCTURE <ls_input> TO FIELD-SYMBOL(<fs_tbl>).
      IF sy-subrc = 0.
        CLEAR ls_ptab.
        GET REFERENCE OF <fs_tbl> INTO ls_ptab-value.
        ls_ptab-name = ls_t-parameter.
        ls_ptab-kind = abap_func_tables.
        INSERT ls_ptab INTO TABLE lt_ptab.
      ENDIF.
    ENDLOOP.
    " Exporting params of the function are IMPORTED back into fresh data refs.
    LOOP AT lt_export INTO DATA(ls_e).
      DATA(lo_et) = make_elem_type( ls_e ).
      IF lo_et IS BOUND.
        DATA lo_out TYPE REF TO data.
        CREATE DATA lo_out TYPE HANDLE lo_et.
        CLEAR ls_ptab.
        ls_ptab-name  = ls_e-parameter.
        ls_ptab-kind  = abap_func_importing.
        ls_ptab-value = lo_out.
        INSERT ls_ptab INTO TABLE lt_ptab.
      ENDIF.
    ENDLOOP.

    INSERT VALUE #( name = 'OTHERS' value = 99 ) INTO TABLE lt_etab.

    TRY.
        CALL FUNCTION lv_function
          PARAMETER-TABLE lt_ptab
          EXCEPTION-TABLE lt_etab.
      CATCH cx_root INTO DATA(lx_call).
        rs_response = build_error( iv_id = is_message-id iv_code = 'CALL_ERROR' iv_message = lx_call->get_text( ) ).
        RETURN.
    ENDTRY.
    DATA(lv_subrc) = sy-subrc.

    " Serialize exporting results + tables back to JSON using /ui2/cl_json.
    DATA lv_exports TYPE string VALUE '{'.
    DATA lv_first TYPE abap_bool VALUE abap_true.
    LOOP AT lt_ptab INTO DATA(ls_out) WHERE kind = abap_func_importing.
      ASSIGN ls_out-value->* TO FIELD-SYMBOL(<fs_out>).
      IF sy-subrc = 0.
        IF lv_first = abap_false. lv_exports = |{ lv_exports },|. ENDIF.
        DATA(lv_pn) = CONV string( ls_out-name ). CONDENSE lv_pn.
        lv_exports = |{ lv_exports }"{ lv_pn }":{ /ui2/cl_json=>serialize( data = <fs_out> ) }|.
        lv_first = abap_false.
      ENDIF.
    ENDLOOP.
    lv_exports = |{ lv_exports }}|.

    DATA lv_tables TYPE string VALUE '{'.
    lv_first = abap_true.
    LOOP AT lt_ptab INTO ls_out WHERE kind = abap_func_tables.
      ASSIGN ls_out-value->* TO FIELD-SYMBOL(<fs_tab>).
      IF sy-subrc = 0.
        IF lv_first = abap_false. lv_tables = |{ lv_tables },|. ENDIF.
        lv_pn = CONV string( ls_out-name ). CONDENSE lv_pn.
        lv_tables = |{ lv_tables }"{ lv_pn }":{ /ui2/cl_json=>serialize( data = <fs_tab> ) }|.
        lv_first = abap_false.
      ENDIF.
    ENDLOOP.
    lv_tables = |{ lv_tables }}|.

    DATA(lv_json) = |{ '{' }"subrc":{ lv_subrc },"exports":{ lv_exports },"tables":{ lv_tables }{ '}' }|.
    rs_response = VALUE #( id = is_message-id success = abap_true data = lv_json ).
  ENDMETHOD.

  METHOD make_elem_type.
    DATA lv_type TYPE string.
    IF strlen( is_param-typ ) > 0.
      lv_type = is_param-typ.
    ELSEIF strlen( is_param-dbfield ) > 0.
      lv_type = is_param-dbfield.
    ELSE.
      lv_type = 'STRING'.
    ENDIF.
    TRY.
        DATA(lo_descr) = cl_abap_typedescr=>describe_by_name( lv_type ).
        ro_type ?= lo_descr.
      CATCH cx_root.
        TRY.
            ro_type ?= cl_abap_typedescr=>describe_by_name( 'STRING' ).
          CATCH cx_root.
            CLEAR ro_type.
        ENDTRY.
    ENDTRY.
  ENDMETHOD.

  METHOD get_func_interface.
    rv_success = abap_false.
    CLEAR: et_import, et_export, et_changing, et_tables.

    DATA lt_import   TYPE STANDARD TABLE OF rsimp.
    DATA lt_export   TYPE STANDARD TABLE OF rsexp.
    DATA lt_changing TYPE STANDARD TABLE OF rscha.
    DATA lt_tables   TYPE STANDARD TABLE OF rstbl.
    DATA lt_except   TYPE STANDARD TABLE OF rsexc.

    CALL FUNCTION 'FUNCTION_IMPORT_INTERFACE'
      EXPORTING  funcname           = iv_function
      TABLES     import_parameter   = lt_import
                 export_parameter   = lt_export
                 changing_parameter = lt_changing
                 tables_parameter   = lt_tables
                 exception_list     = lt_except
      EXCEPTIONS error_message      = 1
                 function_not_found = 2
                 invalid_name       = 3
                 OTHERS             = 4.
    IF sy-subrc <> 0.
      RETURN.
    ENDIF.

    LOOP AT lt_import INTO DATA(ls_i).
      INSERT VALUE #( parameter = ls_i-parameter kind = 'I' typ = ls_i-typ dbfield = ls_i-dbfield optional = ls_i-optional ) INTO TABLE et_import.
    ENDLOOP.
    LOOP AT lt_export INTO DATA(ls_e).
      INSERT VALUE #( parameter = ls_e-parameter kind = 'E' typ = ls_e-typ dbfield = ls_e-dbfield ) INTO TABLE et_export.
    ENDLOOP.
    LOOP AT lt_changing INTO DATA(ls_c).
      INSERT VALUE #( parameter = ls_c-parameter kind = 'C' typ = ls_c-typ dbfield = ls_c-dbfield optional = ls_c-optional ) INTO TABLE et_changing.
    ENDLOOP.
    LOOP AT lt_tables INTO DATA(ls_t).
      INSERT VALUE #( parameter = ls_t-parameter kind = 'T' typ = ls_t-typ dbfield = ls_t-dbstruct optional = ls_t-optional ) INTO TABLE et_tables.
    ENDLOOP.

    rv_success = abap_true.
  ENDMETHOD.

  METHOD handle_get_metadata.
    DATA(lv_function) = extract_param( iv_params = is_message-params iv_name = 'function' ).
    IF lv_function IS INITIAL.
      rs_response = build_error( iv_id = is_message-id iv_code = 'MISSING_PARAM' iv_message = 'Parameter function is required' ).
      RETURN.
    ENDIF.
    TRANSLATE lv_function TO UPPER CASE.

    DATA lt_import TYPE tt_param_info.
    DATA lt_export TYPE tt_param_info.
    DATA lt_changing TYPE tt_param_info.
    DATA lt_tables TYPE tt_param_info.
    IF get_func_interface( EXPORTING iv_function = CONV #( lv_function )
                           IMPORTING et_import = lt_import et_export = lt_export
                                     et_changing = lt_changing et_tables = lt_tables ) = abap_false.
      rs_response = build_error( iv_id = is_message-id iv_code = 'FUNC_NOT_FOUND' iv_message = |Function { lv_function } not found| ).
      RETURN.
    ENDIF.

    DATA lt_all TYPE tt_param_info.
    APPEND LINES OF lt_import TO lt_all.
    APPEND LINES OF lt_export TO lt_all.
    APPEND LINES OF lt_changing TO lt_all.
    APPEND LINES OF lt_tables TO lt_all.
    DATA(lv_params_json) = /ui2/cl_json=>serialize( data = lt_all pretty_name = /ui2/cl_json=>pretty_mode-low_case ).

    DATA(lv_json) = |{ '{' }"function":"{ lv_function }","parameters":{ lv_params_json }{ '}' }|.
    rs_response = VALUE #( id = is_message-id success = abap_true data = lv_json ).
  ENDMETHOD.

  METHOD handle_search.
    DATA lv_pattern TYPE string.
    lv_pattern = extract_param( iv_params = is_message-params iv_name = 'pattern' ).
    IF lv_pattern IS INITIAL.
      lv_pattern = '%'.
    ENDIF.
    TRANSLATE lv_pattern TO UPPER CASE.
    REPLACE ALL OCCURRENCES OF '*' IN lv_pattern WITH '%'.

    DATA lt_funcs TYPE STANDARD TABLE OF rs38l_fnam.
    SELECT funcname FROM tfdir INTO TABLE lt_funcs
      UP TO 100 ROWS
      WHERE funcname LIKE lv_pattern
      ORDER BY funcname.

    DATA(lv_json) = /ui2/cl_json=>serialize( data = lt_funcs ).
    rs_response = VALUE #( id = is_message-id success = abap_true data = lv_json ).
  ENDMETHOD.

  METHOD handle_ping.
    DATA lv_ts TYPE string.
    lv_ts = sy-datum && sy-uzeit.
    rs_response = VALUE #( id = is_message-id success = abap_true data = '{"pong":true,"timestamp":"' && lv_ts && '"}' ).
  ENDMETHOD.

  METHOD handle_move_to_package.
    DATA(lv_pgmid) = extract_param( iv_params = is_message-params iv_name = 'pgmid' ).
    DATA(lv_object) = extract_param( iv_params = is_message-params iv_name = 'object' ).
    DATA(lv_obj_name) = extract_param( iv_params = is_message-params iv_name = 'obj_name' ).
    DATA(lv_new_pkg) = extract_param( iv_params = is_message-params iv_name = 'new_package' ).

    IF lv_object IS INITIAL OR lv_obj_name IS INITIAL OR lv_new_pkg IS INITIAL.
      rs_response = build_error( iv_id = is_message-id iv_code = 'MISSING_PARAM' iv_message = 'object, obj_name and new_package are required' ).
      RETURN.
    ENDIF.
    IF lv_pgmid IS INITIAL.
      lv_pgmid = 'R3TR'.
    ENDIF.
    TRANSLATE: lv_pgmid TO UPPER CASE, lv_object TO UPPER CASE, lv_obj_name TO UPPER CASE, lv_new_pkg TO UPPER CASE.

    DATA lv_result TYPE string.
    TRY.
        lv_result = zadt_cl_tadir_move=>move_object_and_commit(
          iv_pgmid    = CONV #( lv_pgmid )
          iv_object   = CONV #( lv_object )
          iv_obj_name = CONV #( lv_obj_name )
          iv_new_pkg  = CONV #( lv_new_pkg ) ).
      CATCH cx_root INTO DATA(lx_error).
        rs_response = build_error( iv_id = is_message-id iv_code = 'MOVE_ERROR' iv_message = lx_error->get_text( ) ).
        RETURN.
    ENDTRY.

    DATA(lv_success) = COND string( WHEN lv_result CP 'SUCCESS*' THEN 'true' ELSE 'false' ).
    DATA(lv_json) = |{ '{' }"success":{ lv_success },"message":"{ escape_json( lv_result ) }"{ '}' }|.
    rs_response = VALUE #( id = is_message-id success = abap_true data = lv_json ).
  ENDMETHOD.

  METHOD handle_run_report.
    DATA: lv_report TYPE progname,
          lv_task   TYPE string.

    DATA(lv_report_str) = extract_param( iv_params = is_message-params iv_name = 'report' ).
    IF lv_report_str IS INITIAL.
      rs_response = build_error( iv_id = is_message-id iv_code = 'MISSING_PARAM' iv_message = 'Parameter report is required' ).
      RETURN.
    ENDIF.
    TRANSLATE lv_report_str TO UPPER CASE.
    lv_report = lv_report_str.

    SELECT SINGLE name FROM trdir INTO @DATA(lv_exists) WHERE name = @lv_report.
    IF sy-subrc <> 0.
      rs_response = build_error( iv_id = is_message-id iv_code = 'REPORT_NOT_FOUND' iv_message = |Report { lv_report } not found| ).
      RETURN.
    ENDIF.

    lv_task = |VSP_{ sy-uzeit }|.
    TRY.
        CALL FUNCTION 'RFC_ABAP_INSTALL_AND_RUN'
          STARTING NEW TASK lv_task
          EXPORTING  program_name          = lv_report
          EXCEPTIONS system_failure        = 1
                     communication_failure = 2
                     resource_failure      = 3
                     OTHERS                = 4.
        IF sy-subrc <> 0.
          rs_response = build_error( iv_id = is_message-id iv_code = 'RFC_ERROR' iv_message = |Async RFC failed: { sy-subrc }| ).
          RETURN.
        ENDIF.
      CATCH cx_root INTO DATA(lx_error).
        rs_response = build_error( iv_id = is_message-id iv_code = 'RFC_ERROR' iv_message = lx_error->get_text( ) ).
        RETURN.
    ENDTRY.

    DATA(lv_json) = |{ '{' }"status":"started","report":"{ lv_report }","task":"{ lv_task }","mode":"async_rfc"{ '}' }|.
    rs_response = VALUE #( id = is_message-id success = abap_true data = lv_json ).
  ENDMETHOD.

  METHOD extract_param.
    DATA lv_name TYPE string.
    lv_name = iv_name.
    CONDENSE lv_name.
    DATA lv_regex TYPE string.
    CONCATENATE '"' lv_name '":' INTO lv_regex.
    DATA lv_pos TYPE i.
    FIND lv_regex IN iv_params MATCH OFFSET lv_pos.
    IF sy-subrc = 0.
      DATA lv_rest TYPE string.
      lv_rest = iv_params+lv_pos.
      FIND REGEX ':\s*"([^"]*)"' IN lv_rest SUBMATCHES rv_value.
    ENDIF.
  ENDMETHOD.

  METHOD escape_json.
    rv_escaped = iv_string.
    REPLACE ALL OCCURRENCES OF '\' IN rv_escaped WITH '\\'.
    REPLACE ALL OCCURRENCES OF '"' IN rv_escaped WITH '\"'.
    REPLACE ALL OCCURRENCES OF cl_abap_char_utilities=>cr_lf IN rv_escaped WITH '\n'.
    REPLACE ALL OCCURRENCES OF cl_abap_char_utilities=>newline IN rv_escaped WITH '\n'.
    REPLACE ALL OCCURRENCES OF cl_abap_char_utilities=>horizontal_tab IN rv_escaped WITH '\t'.
  ENDMETHOD.

  METHOD build_error.
    rs_response = VALUE #(
      id      = iv_id
      success = abap_false
      error   = |{ '{' }"code":"{ iv_code }","message":"{ escape_json( iv_message ) }"{ '}' }| ).
  ENDMETHOD.

ENDCLASS.
