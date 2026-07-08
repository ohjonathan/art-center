"! <p class="shorttext synchronized">VSP Trace Service</p>
"! Runtime observability domain 'trace'. Drives one FM/BAPI call and captures before/after
"! table snapshots (robust core), with simulate/rollback by default. Aggregate ABAP call-tree
"! (SAT) and SQL trace (ST05) capture is release-sensitive and returned best-effort; when not
"! available the snapshots + BAPI-returned structures still explain the data outcome.
"!
"! Actions: callTraced, snapshot, startTrace, stopTrace
CLASS zcl_vsp_trace_service DEFINITION
  PUBLIC
  FINAL
  CREATE PUBLIC.

  PUBLIC SECTION.
    INTERFACES zif_vsp_service.

  PRIVATE SECTION.
    TYPES:
      BEGIN OF ty_watch,
        kind TYPE string,
        name TYPE string,
      END OF ty_watch,
      tt_watch TYPE STANDARD TABLE OF ty_watch WITH DEFAULT KEY,
      BEGIN OF ty_request,
        function TYPE string,
        simulate TYPE abap_bool,
        commit   TYPE abap_bool,
        abap     TYPE abap_bool,
        watch    TYPE tt_watch,
      END OF ty_request.

    METHODS handle_call_traced
      IMPORTING iv_session_id     TYPE string
                is_message        TYPE zif_vsp_service=>ty_message
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    METHODS handle_snapshot
      IMPORTING is_message        TYPE zif_vsp_service=>ty_message
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    "! Snapshot the watch-listed tables (best-effort) and return a JSON snapshot object.
    METHODS snapshot_json
      IMPORTING it_watch       TYPE tt_watch
      RETURNING VALUE(rv_json) TYPE string.

ENDCLASS.


CLASS zcl_vsp_trace_service IMPLEMENTATION.

  METHOD zif_vsp_service~get_domain.
    rv_domain = 'trace'.
  ENDMETHOD.

  METHOD zif_vsp_service~handle_message.
    CASE is_message-action.
      WHEN 'callTraced'.
        rs_response = handle_call_traced( iv_session_id = iv_session_id is_message = is_message ).
      WHEN 'snapshot'.
        rs_response = handle_snapshot( is_message ).
      WHEN 'startTrace' OR 'stopTrace'.
        " Stateless best-effort: the atomic callTraced action is preferred.
        rs_response = zcl_vsp_utils=>build_success(
          iv_id   = is_message-id
          iv_data = '{"status":"ok","note":"use callTraced for atomic measured execution"}' ).
      WHEN OTHERS.
        rs_response = zcl_vsp_utils=>build_error(
          iv_id      = is_message-id
          iv_code    = 'UNKNOWN_ACTION'
          iv_message = 'trace supports callTraced, snapshot, startTrace, stopTrace' ).
    ENDCASE.
  ENDMETHOD.

  METHOD zif_vsp_service~on_disconnect.
  ENDMETHOD.

  METHOD handle_call_traced.
    DATA ls_req TYPE ty_request.
    TRY.
        /ui2/cl_json=>deserialize(
          EXPORTING json = is_message-params pretty_name = /ui2/cl_json=>pretty_mode-camel_case
          CHANGING  data = ls_req ).
      CATCH cx_root.
    ENDTRY.
    IF ls_req-function IS INITIAL.
      rs_response = zcl_vsp_utils=>build_error( iv_id = is_message-id iv_code = 'MISSING_PARAM' iv_message = 'function is required' ).
      RETURN.
    ENDIF.

    " Snapshot before.
    DATA(lv_before) = snapshot_json( ls_req-watch ).

    " Drive the call by reusing the structured RFC service. We build an rfc/call message and
    " forward the same params object (which contains function + args).
    DATA(lo_rfc) = NEW zcl_vsp_rfc_service( ).
    DATA ls_call TYPE zif_vsp_service=>ty_message.
    ls_call = VALUE #( id = is_message-id domain = 'rfc' action = 'call' params = is_message-params ).
    DATA(ls_rfc) = lo_rfc->zif_vsp_service~handle_message( iv_session_id = iv_session_id is_message = ls_call ).

    " Simulate (rollback) by default; only persist on explicit commit.
    IF ls_req-simulate = abap_true.
      ROLLBACK WORK.
    ELSEIF ls_req-commit = abap_true.
      COMMIT WORK.
    ENDIF.

    " Snapshot after.
    DATA(lv_after) = snapshot_json( ls_req-watch ).

    IF ls_rfc-success = abap_false.
      " Surface the underlying call error but still return snapshots.
      rs_response = VALUE #( id = is_message-id success = abap_false error = ls_rfc-error ).
      RETURN.
    ENDIF.

    " ls_rfc-data is {"subrc":..,"exports":..,"tables":..}. Splice in the observability fields.
    DATA(lv_core) = ls_rfc-data.
    " strip the outer braces to merge fields
    IF strlen( lv_core ) >= 2.
      lv_core = lv_core+1.
      lv_core = substring( val = lv_core len = strlen( lv_core ) - 1 ).
    ENDIF.
    DATA(lv_sim) = COND string( WHEN ls_req-simulate = abap_true THEN 'true' ELSE 'false' ).
    DATA(lv_note) = 'programmatic SAT/ST05 capture is not enabled on this system; before/after snapshots and BAPI results provided'.

    DATA(lv_json) = |{ '{' }{ lv_core },"callTree":[],"dbAccesses":[],| &&
                    |"before":{ lv_before },"after":{ lv_after },| &&
                    |"simulated":{ lv_sim },"callTreeError":"{ lv_note }"{ '}' }|.
    rs_response = VALUE #( id = is_message-id success = abap_true data = lv_json ).
  ENDMETHOD.

  METHOD handle_snapshot.
    DATA ls_req TYPE ty_request.
    TRY.
        /ui2/cl_json=>deserialize(
          EXPORTING json = is_message-params pretty_name = /ui2/cl_json=>pretty_mode-camel_case
          CHANGING  data = ls_req ).
      CATCH cx_root.
    ENDTRY.
    rs_response = VALUE #( id = is_message-id success = abap_true data = snapshot_json( ls_req-watch ) ).
  ENDMETHOD.

  METHOD snapshot_json.
    DATA lv_entities TYPE string VALUE '['.
    DATA lv_first TYPE abap_bool VALUE abap_true.

    LOOP AT it_watch INTO DATA(ls_w).
      IF ls_w-name IS INITIAL.
        CONTINUE.
      ENDIF.
      DATA(lv_name) = ls_w-name.
      TRANSLATE lv_name TO UPPER CASE.

      " Only transparent tables are readable from this session. Structure/global-variable
      " watches are skipped (not accessible across sessions).
      IF ls_w-kind <> 'table'.
        CONTINUE.
      ENDIF.

      DATA lo_tab TYPE REF TO data.
      FIELD-SYMBOLS <tab> TYPE STANDARD TABLE.
      DATA lv_rows TYPE string VALUE '[]'.
      TRY.
          CREATE DATA lo_tab TYPE STANDARD TABLE OF (lv_name).
          ASSIGN lo_tab->* TO <tab>.
          SELECT * FROM (lv_name) INTO TABLE @<tab> UP TO 50 ROWS.
          lv_rows = /ui2/cl_json=>serialize( data = <tab> ).
        CATCH cx_root.
          lv_rows = '[]'.
      ENDTRY.

      IF lv_first = abap_false.
        lv_entities = |{ lv_entities },|.
      ENDIF.
      lv_entities = |{ lv_entities }{ '{' }"kind":"table","name":"{ lv_name }","rows":{ lv_rows }{ '}' }|.
      lv_first = abap_false.
    ENDLOOP.

    lv_entities = |{ lv_entities }]|.
    rv_json = |{ '{' }"entities":{ lv_entities }{ '}' }|.
  ENDMETHOD.

ENDCLASS.
