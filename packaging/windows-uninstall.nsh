; MyGo owns the install, shortcuts and uninstall entry. This hook only adds
; the opt-in page and calls the same cleanup used by the macOS App.
!include "nsDialogs.nsh"
!include "LogicLib.nsh"

Var SunaRemoveData
Var SunaDataCheckbox

LangString SUNA_UN_PAGE ${LANG_ENGLISH} "Suna data"
LangString SUNA_UN_PAGE ${LANG_SIMPCHINESE} "Suna 数据"
LangString SUNA_UN_SUMMARY ${LANG_ENGLISH} "The App and its preferences will be removed. Shared data is kept by default. An App-installed Runtime is removed only if verified and not in use."
LangString SUNA_UN_SUMMARY ${LANG_SIMPCHINESE} "将移除 App 和它的偏好设置。默认保留共享数据；仅移除能确认由 App 下载且未被使用的运行组件。"
LangString SUNA_UN_OPTION ${LANG_ENGLISH} "Also delete shared data (~/.suna)"
LangString SUNA_UN_OPTION ${LANG_SIMPCHINESE} "同时删除共享数据（~/.suna）"
LangString SUNA_UN_CONFIRM ${LANG_ENGLISH} "Permanently delete the conversations, settings, credentials and attachments in ~/.suna? This also affects the terminal client and cannot be undone."
LangString SUNA_UN_CONFIRM ${LANG_SIMPCHINESE} "永久删除 ~/.suna 中的会话、配置、凭据和附件？这也会影响终端版，且无法撤销。"
LangString SUNA_UN_INCOMPLETE ${LANG_ENGLISH} "Some preferences, logs or Runtime files could not be removed. Close the terminal client and check the remaining files before deleting anything manually."
LangString SUNA_UN_INCOMPLETE ${LANG_SIMPCHINESE} "部分偏好、日志或运行组件文件未能清理。请退出终端版，并核对剩余文件后再手动处理。"

!macro customUnPage
  !insertmacro MUI_HEADER_TEXT "$(SUNA_UN_PAGE)" "$(SUNA_UN_OPTION)"
  nsDialogs::Create 1018
  Pop $0
  ${If} $0 == error
    StrCpy $SunaRemoveData ${BST_UNCHECKED}
    Abort
  ${EndIf}
  ${NSD_CreateLabel} 0 0 100% 44u "$(SUNA_UN_SUMMARY)"
  Pop $0
  ${NSD_CreateCheckbox} 0 50u 100% 16u "$(SUNA_UN_OPTION)"
  Pop $SunaDataCheckbox
  ${If} $SunaRemoveData == ${BST_CHECKED}
    ${NSD_Check} $SunaDataCheckbox
  ${EndIf}
  nsDialogs::Show
!macroend

!macro customUnPageLeave
  ${NSD_GetState} $SunaDataCheckbox $SunaRemoveData
!macroend

!macro customUnConfirmLeave
  ${If} $SunaRemoveData == ${BST_CHECKED}
    MessageBox MB_YESNO|MB_ICONEXCLAMATION|MB_DEFBUTTON2 "$(SUNA_UN_CONFIRM)" IDYES suna_confirmed
    Abort
    suna_confirmed:
  ${EndIf}
!macroend

!macro customUnInstall
  ; Silent uninstall never opts into deleting shared data.
  StrCpy $0 "--suna-uninstall=keep-data"
  ${IfNot} ${Silent}
    ${If} $SunaRemoveData == ${BST_CHECKED}
      StrCpy $0 "--suna-uninstall=delete-shared-data"
    ${EndIf}
  ${EndIf}
  ClearErrors
  ExecWait '"$INSTDIR\Suna.exe" $0' $1
  ${If} ${Errors}
  ${OrIf} $1 != 0
    DetailPrint "$(SUNA_UN_INCOMPLETE)"
    MessageBox MB_OK|MB_ICONEXCLAMATION "$(SUNA_UN_INCOMPLETE)" /SD IDOK
  ${EndIf}
  ; MyGo removes shortcuts and registry entries before this macro. Its own
  ; recursive RMDir follows, so return early and delete only known files:
  ; anything else the user put in this folder stays.
  SetOutPath "$TEMP"
  Delete "$INSTDIR\Suna.exe"
  Delete "$INSTDIR\icon.png"
  Delete "$INSTDIR\.mygo-files"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Return
!macroend
