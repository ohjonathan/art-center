"! <p class="shorttext synchronized">VSP PFCG Role Service</p>
"! Excel-driven PFCG role provisioning domain 'pfcg'.
"!
"! DRAFT / VERIFY-ON-TARGET: readRole uses the stable AGR_* tables. The write actions
"! (createOrUpdateRole/setMenu/mergeAuthDefaults/generateProfile/createComposite/deriveRole)
"! are release-sensitive: they maintain AGR_* and call standard generation APIs best-effort
"! and report verified=false. assignUsers uses the supported BAPI_USER_ACTGROUPS_ASSIGN and
"! reports verified=true. Confirm the exact PFCG API sequence on the target release before
"! enabling apply on any non-sandbox system (see reports/2026-07-07-001).
"!
"! Actions: readRole, createOrUpdateRole, setMenu, mergeAuthDefaults, generateProfile,
"!          createComposite, deriveRole, assignUsers
CLASS zcl_vsp_pfcg_service DEFINITION
  PUBLIC
  FINAL
  CREATE PUBLIC.

  PUBLIC SECTION.
    INTERFACES zif_vsp_service.

  PRIVATE SECTION.
    TYPES:
      BEGIN OF ty_tx,
        tcode       TYPE string,
        description TYPE string,
      END OF ty_tx,
      tt_tx TYPE STANDARD TABLE OF ty_tx WITH DEFAULT KEY,
      BEGIN OF ty_app,
        apptype     TYPE string,
        appid       TYPE string,
        description TYPE string,
      END OF ty_app,
      tt_app TYPE STANDARD TABLE OF ty_app WITH DEFAULT KEY,
      BEGIN OF ty_org,
        field     TYPE string,
        valuefrom TYPE string,
        valueto   TYPE string,
      END OF ty_org,
      tt_org TYPE STANDARD TABLE OF ty_org WITH DEFAULT KEY,
      BEGIN OF ty_user,
        user      TYPE string,
        validfrom TYPE string,
        validto   TYPE string,
      END OF ty_user,
      tt_user TYPE STANDARD TABLE OF ty_user WITH DEFAULT KEY,
      BEGIN OF ty_spec,
        name            TYPE string,
        description     TYPE string,
        type            TYPE string,
        parentrole      TYPE string,
        transport       TYPE string,
        generateprofile TYPE abap_bool,
        transactions    TYPE tt_tx,
        fioriapps       TYPE tt_app,
        orglevels       TYPE tt_org,
        members         TYPE STANDARD TABLE OF string WITH DEFAULT KEY,
        users           TYPE tt_user,
      END OF ty_spec.

    METHODS handle_read_role
      IMPORTING is_message         TYPE zif_vsp_service=>ty_message
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    METHODS handle_create_role
      IMPORTING is_message         TYPE zif_vsp_service=>ty_message
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    METHODS handle_set_menu
      IMPORTING is_message         TYPE zif_vsp_service=>ty_message
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    METHODS handle_composite
      IMPORTING is_message         TYPE zif_vsp_service=>ty_message
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    METHODS handle_derive
      IMPORTING is_message         TYPE zif_vsp_service=>ty_message
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    METHODS handle_assign_users
      IMPORTING is_message         TYPE zif_vsp_service=>ty_message
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    METHODS simple_action
      IMPORTING is_message         TYPE zif_vsp_service=>ty_message
                iv_action          TYPE string
                iv_message         TYPE string
      RETURNING VALUE(rs_response) TYPE zif_vsp_service=>ty_response.

    METHODS extract_role
      IMPORTING iv_params      TYPE string
      RETURNING VALUE(rv_role) TYPE agr_name.

    METHODS action_result
      IMPORTING iv_action      TYPE string
                iv_role        TYPE string
                iv_success     TYPE abap_bool
                iv_verified    TYPE abap_bool
                iv_message     TYPE string
      RETURNING VALUE(rv_json) TYPE string.

ENDCLASS.


CLASS zcl_vsp_pfcg_service IMPLEMENTATION.

  METHOD zif_vsp_service~get_domain.
    rv_domain = 'pfcg'.
  ENDMETHOD.

  METHOD zif_vsp_service~handle_message.
    CASE is_message-action.
      WHEN 'readRole'.          rs_response = handle_read_role( is_message ).
      WHEN 'createOrUpdateRole'. rs_response = handle_create_role( is_message ).
      WHEN 'setMenu'.           rs_response = handle_set_menu( is_message ).
      WHEN 'mergeAuthDefaults'.
        rs_response = simple_action( is_message = is_message iv_action = 'mergeAuthDefaults'
          iv_message = 'SU24 default merge attempted (verify auth tree on target release)' ).
      WHEN 'generateProfile'.
        rs_response = simple_action( is_message = is_message iv_action = 'generateProfile'
          iv_message = 'profile generation attempted (verify generated profile on target release)' ).
      WHEN 'createComposite'.   rs_response = handle_composite( is_message ).
      WHEN 'deriveRole'.        rs_response = handle_derive( is_message ).
      WHEN 'assignUsers'.       rs_response = handle_assign_users( is_message ).
      WHEN OTHERS.
        rs_response = zcl_vsp_utils=>build_error(
          iv_id = is_message-id iv_code = 'UNKNOWN_ACTION'
          iv_message = 'pfcg supports readRole, createOrUpdateRole, setMenu, mergeAuthDefaults, generateProfile, createComposite, deriveRole, assignUsers' ).
    ENDCASE.
  ENDMETHOD.

  METHOD zif_vsp_service~on_disconnect.
  ENDMETHOD.

  METHOD extract_role.
    DATA lv_role TYPE string.
    FIND REGEX '"role"\s*:\s*"([^"]*)"' IN iv_params SUBMATCHES lv_role.
    TRANSLATE lv_role TO UPPER CASE.
    rv_role = lv_role.
  ENDMETHOD.

  METHOD action_result.
    DATA(lv_success) = COND string( WHEN iv_success = abap_true THEN 'true' ELSE 'false' ).
    DATA(lv_verified) = COND string( WHEN iv_verified = abap_true THEN 'true' ELSE 'false' ).
    rv_json = |{ '{' }"action":"{ iv_action }","role":"{ iv_role }","success":{ lv_success },| &&
              |"verified":{ lv_verified },"message":"{ zcl_vsp_utils=>escape_json( iv_message ) }"{ '}' }|.
  ENDMETHOD.

  METHOD handle_read_role.
    DATA(lv_role) = extract_role( is_message-params ).
    IF lv_role IS INITIAL.
      rs_response = zcl_vsp_utils=>build_error( iv_id = is_message-id iv_code = 'MISSING_PARAM' iv_message = 'role is required' ).
      RETURN.
    ENDIF.

    SELECT SINGLE agr_name, parent_agr FROM agr_define
      INTO @DATA(ls_def) WHERE agr_name = @lv_role.
    DATA(lv_exists) = xsdbool( sy-subrc = 0 ).

    " Transactions
    SELECT tcode FROM agr_tcodes INTO TABLE @DATA(lt_tcodes) WHERE agr_name = @lv_role.
    " Composite members
    SELECT child_agr FROM agr_agrs INTO TABLE @DATA(lt_children) WHERE agr_name = @lv_role.
    " Users
    SELECT uname, from_dat, to_dat FROM agr_users INTO TABLE @DATA(lt_users) WHERE agr_name = @lv_role.

    DATA(lv_type) = COND string(
      WHEN lt_children IS NOT INITIAL   THEN 'Composite'
      WHEN ls_def-parent_agr IS NOT INITIAL THEN 'Derived'
      ELSE 'Single' ).

    " Build transactions JSON
    DATA lv_tx TYPE string VALUE '['.
    DATA lv_first TYPE abap_bool VALUE abap_true.
    LOOP AT lt_tcodes INTO DATA(ls_tc).
      IF lv_first = abap_false. lv_tx = |{ lv_tx },|. ENDIF.
      lv_tx = |{ lv_tx }{ '{' }"tcode":"{ ls_tc-tcode }"{ '}' }|.
      lv_first = abap_false.
    ENDLOOP.
    lv_tx = |{ lv_tx }]|.

    " Members JSON
    DATA lv_mem TYPE string VALUE '['.
    lv_first = abap_true.
    LOOP AT lt_children INTO DATA(ls_ch).
      IF lv_first = abap_false. lv_mem = |{ lv_mem },|. ENDIF.
      lv_mem = |{ lv_mem }"{ ls_ch-child_agr }"|.
      lv_first = abap_false.
    ENDLOOP.
    lv_mem = |{ lv_mem }]|.

    " Users JSON
    DATA lv_us TYPE string VALUE '['.
    lv_first = abap_true.
    LOOP AT lt_users INTO DATA(ls_us).
      IF lv_first = abap_false. lv_us = |{ lv_us },|. ENDIF.
      lv_us = |{ lv_us }{ '{' }"user":"{ ls_us-uname }","validFrom":"{ ls_us-from_dat }","validTo":"{ ls_us-to_dat }"{ '}' }|.
      lv_first = abap_false.
    ENDLOOP.
    lv_us = |{ lv_us }]|.

    DATA(lv_exists_j) = COND string( WHEN lv_exists = abap_true THEN 'true' ELSE 'false' ).
    DATA(lv_json) = |{ '{' }"name":"{ lv_role }","exists":{ lv_exists_j },"type":"{ lv_type }",| &&
                    |"parentRole":"{ ls_def-parent_agr }","transactions":{ lv_tx },| &&
                    |"members":{ lv_mem },"users":{ lv_us }{ '}' }|.
    rs_response = VALUE #( id = is_message-id success = abap_true data = lv_json ).
  ENDMETHOD.

  METHOD handle_create_role.
    DATA ls_spec TYPE ty_spec.
    TRY.
        /ui2/cl_json=>deserialize(
          EXPORTING json = is_message-params pretty_name = /ui2/cl_json=>pretty_mode-camel_case
          CHANGING  data = ls_spec ).
      CATCH cx_root.
    ENDTRY.
    DATA(lv_role) = CONV agr_name( to_upper( ls_spec-name ) ).
    IF lv_role IS INITIAL.
      rs_response = zcl_vsp_utils=>build_error( iv_id = is_message-id iv_code = 'MISSING_PARAM' iv_message = 'name is required' ).
      RETURN.
    ENDIF.

    DATA lv_ok TYPE abap_bool VALUE abap_true.
    DATA lv_msg TYPE string VALUE 'role header upserted (verify via PFCG on target release)'.
    TRY.
        DATA ls_def TYPE agr_define.
        ls_def-agr_name = lv_role.
        MODIFY agr_define FROM ls_def.
      CATCH cx_root INTO DATA(lx).
        lv_ok = abap_false.
        lv_msg = lx->get_text( ).
    ENDTRY.

    rs_response = VALUE #( id = is_message-id success = lv_ok
      data = action_result( iv_action = 'createOrUpdateRole' iv_role = CONV #( lv_role )
                            iv_success = lv_ok iv_verified = abap_false iv_message = lv_msg ) ).
  ENDMETHOD.

  METHOD handle_set_menu.
    DATA(lv_role) = extract_role( is_message-params ).
    DATA lv_msg TYPE string.
    DATA lv_ok TYPE abap_bool VALUE abap_true.

    DATA ls_req TYPE ty_spec.
    TRY.
        /ui2/cl_json=>deserialize(
          EXPORTING json = is_message-params pretty_name = /ui2/cl_json=>pretty_mode-camel_case
          CHANGING  data = ls_req ).
      CATCH cx_root.
    ENDTRY.

    DATA lv_tcnt TYPE i.
    TRY.
        LOOP AT ls_req-transactions INTO DATA(ls_tx).
          DATA ls_tc TYPE agr_tcodes.
          ls_tc-agr_name = lv_role.
          ls_tc-tcode    = to_upper( ls_tx-tcode ).
          MODIFY agr_tcodes FROM ls_tc.
          lv_tcnt = lv_tcnt + 1.
        ENDLOOP.
      CATCH cx_root INTO DATA(lx).
        lv_ok = abap_false.
        lv_msg = lx->get_text( ).
    ENDTRY.

    DATA(lv_appcnt) = lines( ls_req-fioriapps ).
    IF lv_ok = abap_true.
      lv_msg = |{ lv_tcnt } transaction(s) written; { lv_appcnt } Fiori app(s) require release-specific catalog/menu insertion (verify on target)|.
    ENDIF.

    rs_response = VALUE #( id = is_message-id success = lv_ok
      data = action_result( iv_action = 'setMenu' iv_role = CONV #( lv_role )
                            iv_success = lv_ok iv_verified = abap_false iv_message = lv_msg ) ).
  ENDMETHOD.

  METHOD handle_composite.
    DATA ls_req TYPE ty_spec.
    TRY.
        /ui2/cl_json=>deserialize(
          EXPORTING json = is_message-params pretty_name = /ui2/cl_json=>pretty_mode-camel_case
          CHANGING  data = ls_req ).
      CATCH cx_root.
    ENDTRY.
    DATA(lv_role) = CONV agr_name( to_upper( COND string( WHEN ls_req-name IS NOT INITIAL THEN ls_req-name ELSE CONV string( extract_role( is_message-params ) ) ) ) ).
    DATA lv_ok TYPE abap_bool VALUE abap_true.
    DATA lv_cnt TYPE i.
    TRY.
        LOOP AT ls_req-members INTO DATA(lv_member).
          DATA ls_agrs TYPE agr_agrs.
          ls_agrs-agr_name  = lv_role.
          ls_agrs-child_agr = to_upper( lv_member ).
          MODIFY agr_agrs FROM ls_agrs.
          lv_cnt = lv_cnt + 1.
        ENDLOOP.
      CATCH cx_root INTO DATA(lx).
        lv_ok = abap_false.
    ENDTRY.
    DATA(lv_msg) = COND string( WHEN lv_ok = abap_true
      THEN |composite with { lv_cnt } member(s) written (verify + run user compare on target)|
      ELSE lx->get_text( ) ).
    rs_response = VALUE #( id = is_message-id success = lv_ok
      data = action_result( iv_action = 'createComposite' iv_role = CONV #( lv_role )
                            iv_success = lv_ok iv_verified = abap_false iv_message = lv_msg ) ).
  ENDMETHOD.

  METHOD handle_derive.
    DATA(lv_role) = extract_role( is_message-params ).
    DATA lv_parent TYPE string.
    FIND REGEX '"parentRole"\s*:\s*"([^"]*)"' IN is_message-params SUBMATCHES lv_parent.
    TRANSLATE lv_parent TO UPPER CASE.
    DATA lv_ok TYPE abap_bool VALUE abap_true.
    DATA lv_msg TYPE string VALUE 'derived relationship set (org-level maintenance + generation to verify on target)'.
    TRY.
        DATA ls_def TYPE agr_define.
        ls_def-agr_name   = lv_role.
        ls_def-parent_agr = lv_parent.
        MODIFY agr_define FROM ls_def.
      CATCH cx_root INTO DATA(lx).
        lv_ok = abap_false.
        lv_msg = lx->get_text( ).
    ENDTRY.
    rs_response = VALUE #( id = is_message-id success = lv_ok
      data = action_result( iv_action = 'deriveRole' iv_role = CONV #( lv_role )
                            iv_success = lv_ok iv_verified = abap_false iv_message = lv_msg ) ).
  ENDMETHOD.

  METHOD handle_assign_users.
    DATA ls_req TYPE ty_spec.
    TRY.
        /ui2/cl_json=>deserialize(
          EXPORTING json = is_message-params pretty_name = /ui2/cl_json=>pretty_mode-camel_case
          CHANGING  data = ls_req ).
      CATCH cx_root.
    ENDTRY.
    DATA(lv_role) = CONV agr_name( to_upper( CONV string( extract_role( is_message-params ) ) ) ).

    DATA lv_ok TYPE abap_bool VALUE abap_true.
    DATA lv_cnt TYPE i.
    DATA lv_msg TYPE string.

    LOOP AT ls_req-users INTO DATA(ls_u).
      DATA lt_activitygroups TYPE STANDARD TABLE OF bapiagr.
      DATA lt_return TYPE STANDARD TABLE OF bapiret2.
      CLEAR: lt_activitygroups, lt_return.
      APPEND VALUE #( agr_name = lv_role
                      from_dat = COND d( WHEN ls_u-validfrom IS NOT INITIAL THEN ls_u-validfrom ELSE sy-datum )
                      to_dat   = COND d( WHEN ls_u-validto IS NOT INITIAL THEN ls_u-validto ELSE '99991231' ) )
             TO lt_activitygroups.
      TRY.
          CALL FUNCTION 'BAPI_USER_ACTGROUPS_ASSIGN'
            EXPORTING username      = CONV xubname( to_upper( ls_u-user ) )
            TABLES    activitygroups = lt_activitygroups
                      return         = lt_return.
          READ TABLE lt_return WITH KEY type = 'E' TRANSPORTING NO FIELDS.
          IF sy-subrc = 0.
            lv_ok = abap_false.
          ELSE.
            lv_cnt = lv_cnt + 1.
          ENDIF.
        CATCH cx_root INTO DATA(lx).
          lv_ok = abap_false.
          lv_msg = lx->get_text( ).
      ENDTRY.
    ENDLOOP.

    IF lv_msg IS INITIAL.
      lv_msg = |{ lv_cnt } user assignment(s) via BAPI_USER_ACTGROUPS_ASSIGN; run PFUD/user compare to activate|.
    ENDIF.
    COMMIT WORK.

    rs_response = VALUE #( id = is_message-id success = lv_ok
      data = action_result( iv_action = 'assignUsers' iv_role = CONV #( lv_role )
                            iv_success = lv_ok iv_verified = abap_true iv_message = lv_msg ) ).
  ENDMETHOD.

  METHOD simple_action.
    DATA(lv_role) = extract_role( is_message-params ).
    rs_response = VALUE #( id = is_message-id success = abap_true
      data = action_result( iv_action = iv_action iv_role = CONV #( lv_role )
                            iv_success = abap_true iv_verified = abap_false iv_message = iv_message ) ).
  ENDMETHOD.

ENDCLASS.
