; Hooks for MyGo's per-user NSIS installer. The framework creates the
; shortcuts, records InstallLocation, closes the app, and writes Uninstall.exe.
!define SJTU_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\me.changyo.sjtumcp"
!include "StrFunc.nsh"
${StrStr}
Var ExistingFolder

; MUI's directory page disables Install when .onVerifyInstDir aborts.
; Explain why in the existing header. Silent installs skip the page entirely.
!macro verifyFolder
  StrCpy $2 "请选择不含分号或百分号的目录，以便在终端使用 SJTU-MCP。"
  ${StrStr} $0 "$INSTDIR" ";"
  StrCmp $0 "" 0 invalid
  ${StrStr} $0 "$INSTDIR" "%"
  StrCmp $0 "" 0 invalid
  StrCmp $ExistingFolder "" fresh
  StrCpy $2 "已安装 SJTU-MCP，请使用原目录。更换位置前请先卸载。"
  StrCmp $ExistingFolder $INSTDIR 0 invalid
  StrCpy $2 "将更新此目录中的 SJTU-MCP，保留账号和设置。"
  Goto ok
  fresh:
  StrCpy $2 "此目录已有其他文件，请为 SJTU-MCP 选择一个空文件夹。"
  ${DirState} "$INSTDIR" $0
  StrCmp $0 1 invalid
  StrCpy $2 "仅为当前用户安装，并添加到开始菜单。"
  Goto ok
  invalid:
  IfSilent +3
  GetDlgItem $1 $HWNDPARENT 1038
  SendMessage $1 ${WM_SETTEXT} 0 "STR:$2"
  SetErrorLevel 3
  Abort
  ok:
  IfSilent +3
  GetDlgItem $1 $HWNDPARENT 1038
  SendMessage $1 ${WM_SETTEXT} 0 "STR:$2"
  SetErrorLevel 0
!macroend

!macro customInit
  ReadRegStr $ExistingFolder HKCU "${SJTU_KEY}" "InstallLocation"
  StrCmp $ExistingFolder "" 0 reuse
  ; A single-file or npx launch may already have prepared the default copy.
  IfFileExists "$LOCALAPPDATA\Programs\SJTU-MCP\sjtu-mcp.exe" 0 check
  IfFileExists "$LOCALAPPDATA\Programs\SJTU-MCP\sjtu-mcp.exe.version" 0 check
  StrCpy $ExistingFolder "$LOCALAPPDATA\Programs\SJTU-MCP"
  reuse:
  StrCpy $INSTDIR $ExistingFolder
  check:
  IfSilent 0 done
  !insertmacro verifyFolder
  done:
!macroend

Function .onVerifyInstDir
  !insertmacro verifyFolder
FunctionEnd

!macro customInstall
  nsExec::Exec '"$INSTDIR\sjtu-mcp.exe" --mygo-install'
  Pop $0
  StrCmp $0 "0" +4
  MessageBox MB_OK|MB_ICONSTOP "SJTU-MCP 安装未完成，请检查目录权限后重试。" /SD IDOK
  SetErrorLevel 4
  Abort
!macroend

; Only the registered directory may be uninstalled, even in silent mode.
Function un.onInit
  ReadRegStr $0 HKCU "${SJTU_KEY}" "InstallLocation"
  StrCmp $0 $INSTDIR +3
  SetErrorLevel 5
  Abort
FunctionEnd

!macro customUnInstallBefore
  IfFileExists "$INSTDIR\sjtu-mcp.exe" 0 done
  nsExec::Exec '"$INSTDIR\sjtu-mcp.exe" --mygo-uninstall'
  Pop $0
  StrCmp $0 "0" done
  MessageBox MB_OK|MB_ICONSTOP "无法更新用户 PATH，请检查权限后重试。" /SD IDOK
  SetErrorLevel 6
  Abort
  done:
!macroend

!macro removeProgram dir
  Delete "${dir}\sjtu-mcp.exe"
  Delete "${dir}\sjtu-mcp.exe.version"
  Delete "${dir}\.mygo-files"
!macroend

; MyGo normally removes the entire tree. Only remove our own files, then
; return from the uninstall section. An unrelated file keeps its directory.
!macro customUnInstall
  SetOutPath "$TEMP"
  !insertmacro removeProgram "$INSTDIR"
  Delete "$INSTDIR\.sjtu-mcp-path"
  !insertmacro removeProgram "$INSTDIR\.mygo-previous"
  Delete "$INSTDIR\.mygo-previous\update"
  Delete "$INSTDIR\.mygo-previous\started.lock"
  RMDir "$INSTDIR\.mygo-previous"
  Delete "$INSTDIR\.lock"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Return
!macroend
