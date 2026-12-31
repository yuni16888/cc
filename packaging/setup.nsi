Target amd64-unicode
RequestExecutionLevel user
SetCompressor /SOLID zlib
!include "MUI2.nsh"
!include "x64.nsh"

!define APP "A8 AI"
!define UNKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\A8AI"
Name "${APP}"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\A8 AI"
ShowInstDetails show
ShowUninstDetails show
!define MUI_ICON "../cmd/a8/app.ico"
!define MUI_UNICON "../cmd/a8/app.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\A8 AI.exe"
!define MUI_FINISHPAGE_RUN_TEXT "立即打开 A8 AI 中文管理界面"
!define MUI_FINISHPAGE_TEXT "已为当前用户安装 A8 AI。首次运行请按向导绑定 Telegram 并授权项目。数据保存在 $LOCALAPPDATA\A8AI，卸载后保留。"
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP "需要 Windows x64 系统。"
    Abort
  ${EndIf}
FunctionEnd

!macro StopA8
  ${If} ${FileExists} "$INSTDIR\A8 AI.exe"
    ExecWait '"$INSTDIR\A8 AI.exe" --quit'
    Sleep 300
  ${EndIf}
!macroend

Section
  SetShellVarContext current
  !insertmacro StopA8
  SetOutPath "$INSTDIR"
  SetOverwrite on
  File /r "${PAYLOAD}/*"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\A8 AI.lnk" "$INSTDIR\A8 AI.exe" "" "$INSTDIR\Uninstall.exe"
  CreateShortcut "$DESKTOP\A8 AI.lnk" "$INSTDIR\A8 AI.exe" "" "$INSTDIR\Uninstall.exe"
  WriteRegStr HKCU "${UNKEY}" "DisplayName" "A8 AI"
  WriteRegStr HKCU "${UNKEY}" "DisplayIcon" "$INSTDIR\Uninstall.exe"
  WriteRegStr HKCU "${UNKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKCU "${UNKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNKEY}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  !insertmacro StopA8
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "A8AI"
  Delete "$SMPROGRAMS\A8 AI.lnk"
  Delete "$DESKTOP\A8 AI.lnk"
  !include "${MANIFEST}"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${UNKEY}"
SectionEnd
