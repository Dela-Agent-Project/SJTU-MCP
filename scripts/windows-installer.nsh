; Hooks for MyGo's per-user NSIS installer. The framework creates the
; shortcuts, records InstallLocation, closes the app, and writes Uninstall.exe.
!define SJTU_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\me.changyo.sjtumcp"
!include "StrFunc.nsh"
${StrStr}
Var ExistingFolder

Var InitialFolder
Var ChooseFolder
Var WelcomePage
Var HeaderImage
Var InstallFont
Var LinkFont

; The same validation is used for one click, the directory page and /S.
; Return the explanatory text in $2 and set the error flag on rejection.
Function CheckFolder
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
  ok:
  ClearErrors
  Return
  invalid:
  SetErrors
FunctionEnd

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
  StrCpy $InitialFolder $INSTDIR
  IfSilent 0 done
  Call CheckFolder
  IfErrors 0 done
  SetErrorLevel 3
  Abort
  done:
!macroend

; Downsample with GDI's HALFTONE filter. NSD_SetStretchedImage drops
; individual pixels on smaller displays, which makes the tagline jagged.
Function ShowHeader
  System::Call 'user32::GetClientRect(p r0, @r1)'
  System::Call '*$1(i, i, i .r1, i .r2)'
  System::Call 'user32::LoadImageW(p 0, w "$PLUGINSDIR\sjtu-header.bmp", i 0, i 0, i 0, i ${LR_LOADFROMFILE}) p .r3'
  System::Call 'gdi32::GetObjectW(p r3, i 24, @r8)'
  System::Call '*$8(i, i .r8, i .r9)'
  System::Call 'gdi32::CreateCompatibleDC(p 0) p .r4'
  System::Call 'gdi32::SelectObject(p r4, p r3) p .r5'
  System::Call 'gdi32::CreateCompatibleDC(p r4) p .r6'
  System::Call 'gdi32::CreateCompatibleBitmap(p r4, i r1, i r2) p .r7'
  StrCpy $HeaderImage $7
  System::Call 'gdi32::SelectObject(p r6, p r7) p .r7'
  System::Call 'gdi32::SetStretchBltMode(p r6, i 4)'
  System::Call 'gdi32::SetBrushOrgEx(p r6, i 0, i 0, p 0)'
  System::Call 'gdi32::StretchBlt(p r6, i 0, i 0, i r1, i r2, p r4, i 0, i 0, i r8, i r9, i 0xCC0020) i .r1'
  System::Call 'gdi32::SelectObject(p r6, p r7)'
  System::Call 'gdi32::SelectObject(p r4, p r5)'
  System::Call 'gdi32::DeleteDC(p r6)'
  System::Call 'gdi32::DeleteDC(p r4)'
  System::Call 'gdi32::DeleteObject(p r3)'
  ${If} $1 == 0
    ${NSD_FreeImage} $HeaderImage
    ${NSD_SetStretchedImage} $0 "$PLUGINSDIR\sjtu-header.bmp" $HeaderImage
  ${Else}
    SendMessage $0 ${STM_SETIMAGE} ${IMAGE_BITMAP} $HeaderImage
  ${EndIf}
FunctionEnd

; Native keyboard-accessible controls. The bitmap contains only the static
; brand artwork and tagline. The full page covers the normal footer here.
Function OneClickPage
  StrCpy $ChooseFolder 0
  StrCpy $INSTDIR $InitialFolder
  nsDialogs::Create 1044
  Pop $WelcomePage
  ${If} $WelcomePage == error
    StrCpy $ChooseFolder 1
    Abort
  ${EndIf}
  Call muiPageLoadFullWindow
  ShowWindow $mui.Line.FullWindow ${SW_HIDE}
  ShowWindow $mui.Button.Next ${SW_HIDE}
  ShowWindow $mui.Button.Back ${SW_HIDE}
  ShowWindow $mui.Button.Cancel ${SW_HIDE}
  System::Call 'user32::GetClientRect(p $HWNDPARENT, @r0)'
  System::Call '*$0(i, i, i .r1, i .r2)'
  System::Call 'user32::SetWindowPos(p $WelcomePage, p 0, i 0, i 0, i r1, i r2, i 0x14)'
  SetCtlColors $WelcomePage 18181B FFFFFF
  InitPluginsDir
  File /oname=$PLUGINSDIR\sjtu-header.bmp "$%NSISCONFDIR%\header.bmp"
  ${NSD_CreateBitmap} 0 0 100% 48% ""
  Pop $0
  Call ShowHeader

  ${NSD_CreateButton} 37% 60% 26% 15% "一键安装"
  Pop $0
  CreateFont $InstallFont "Microsoft YaHei UI" 14 500
  SendMessage $0 ${WM_SETFONT} $InstallFont 1
  ${NSD_OnClick} $0 StartInstall
  ${NSD_CreateLink} 42% 80% 24% 9% "更改安装位置"
  Pop $1
  CreateFont $LinkFont "Microsoft YaHei UI" 10 400 /UNDERLINE
  SendMessage $1 ${WM_SETFONT} $LinkFont 1
  SetCtlColors $1 3F3F46 FFFFFF
  ${NSD_OnClick} $1 SelectFolder
  ${NSD_SetFocus} $0
  nsDialogs::Show

  Call muiPageUnloadFullWindow
  ShowWindow $mui.Button.Back ${SW_SHOW}
  ShowWindow $mui.Button.Next ${SW_SHOW}
  ShowWindow $mui.Button.Cancel ${SW_SHOW}
  ${NSD_FreeImage} $HeaderImage
  System::Call 'gdi32::DeleteObject(p $InstallFont)'
  System::Call 'gdi32::DeleteObject(p $LinkFont)'
FunctionEnd

Function StartInstall
  Pop $0
  ; Let the current control finish its callback before leaving the page.
  System::Call 'user32::PostMessageW(p $HWNDPARENT, i ${WM_COMMAND}, p 1, p 0)'
FunctionEnd

Function SelectFolder
  StrCpy $ChooseFolder 1
  Call StartInstall
FunctionEnd

; Abort in a PRE callback skips just this page, continuing to installation.
; If the default folder is unsafe the user must choose a different one.
Function BeforeDirectory
  StrCmp $ChooseFolder 1 show
  Call CheckFolder
  IfErrors show
  Abort
  show:
FunctionEnd

Function .onVerifyInstDir
  Call CheckFolder
  IfErrors invalid
  SendMessage $mui.Header.SubText ${WM_SETTEXT} 0 "STR:$2"
  Return
  invalid:
  SendMessage $mui.Header.SubText ${WM_SETTEXT} 0 "STR:$2"
  Abort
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
