; The setup program of MuseFlow for PC. tools\Build-Installer.ps1 runs it with
;   /DVERSION=1.2.3  /DSTAGE=<the built app's folder>  /DOUTPUT=<the setup file>
;
; It installs for one user, without administrator rights, into a folder of its
; own. Run with /S it shows nothing and keeps the choices made before; with
; /RELAUNCH too it opens MuseFlow when done, which is how the app updates.

Unicode true
ManifestDPIAware true
SetCompressor /SOLID lzma

!ifndef NAME
!define NAME "MuseFlow"
!endif
; The app's identifier in mygo.json: its Settings > Apps entry and the value
; with which it starts at login go by it.
!ifndef ID
!define ID "com.museflow.pc"
!endif
!define EXE "MuseFlow.exe"
!define DEVELOPER "Mynul Kabir Nayem"
!define EMAIL "mynulkbr@gmail.com"
!define PROFILE "https://github.com/Panduu3163"
!define REPO "https://github.com/Panduu3163/Museflow-PC"
!define UNINSTALL "Software\Microsoft\Windows\CurrentVersion\Uninstall\${ID}"
!define RUN "Software\Microsoft\Windows\CurrentVersion\Run"
!define APPROVED "Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run"
; What MyGo passes when it starts the app at login.
!define LOGINARG "--mygo-opened-at-login"

Name "${NAME}"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\${NAME}"
InstallDirRegKey HKCU "${UNINSTALL}" "InstallLocation"
RequestExecutionLevel user
BrandingText " "

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${NAME}"
VIAddVersionKey "CompanyName" "${DEVELOPER}"
VIAddVersionKey "FileDescription" "${NAME} setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "GPL-3.0"

!include "MUI2.nsh"
!include "nsDialogs.nsh"
!include "FileFunc.nsh"
!include "Sections.nsh"

!define MUI_ICON "museflow.ico"
!define MUI_UNICON "museflow.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "sidebar.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "sidebar.bmp"
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP "header.bmp"
!define MUI_HEADERIMAGE_UNBITMAP "header.bmp"
!define MUI_COMPONENTSPAGE_SMALLDESC
; The pictures are drawn larger than shown and scaled here with averaging, as
; Windows' own stretching makes jagged edges.
!define MUI_CUSTOMFUNCTION_GUIINIT SharpHeader
!define MUI_CUSTOMFUNCTION_UNGUIINIT un.SharpHeader

!define MUI_WELCOMEPAGE_TITLE "Welcome to MuseFlow"
!define MUI_WELCOMEPAGE_TEXT "Music without the noise.$\r$\n$\r$\nNo ads. No payments. Just the songs you love: YouTube Music, the music on your PC, lyrics that follow along, and your year in Wrapped.$\r$\n$\r$\nSetup installs MuseFlow ${VERSION} for you, without administrator rights."
!define MUI_PAGE_CUSTOMFUNCTION_SHOW SharpWelcome
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
Page custom MakerPage MakerPageLeave
!define MUI_FINISHPAGE_TITLE "MuseFlow is ready"
!define MUI_FINISHPAGE_RUN "$INSTDIR\${EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "Open MuseFlow"
!define MUI_FINISHPAGE_LINK "Star MuseFlow on GitHub"
!define MUI_FINISHPAGE_LINK_LOCATION "${REPO}"
!define MUI_PAGE_CUSTOMFUNCTION_SHOW SharpFinish
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

; ---- Sharp pictures ---------------------------------------------------------

!macro SmoothImageFunction PREFIX
; Takes a picture control and, on top of it, a bitmap file: shows the file
; scaled to the control, and leaves the new bitmap on the stack.
Function ${PREFIX}SmoothImage
  Exch $1
  Exch
  Exch $0
  Push $2
  Push $3
  Push $4
  Push $5
  Push $6
  Push $7
  Push $8
  Push $9
  Push $R0
  Push $R1
  Push $R2
  StrCpy $R2 $1

  System::Call '*(i, i, i, i) p .r2'
  System::Call 'user32::GetClientRect(p r0, p r2)'
  System::Call '*$2(i, i, i .r3, i .r4)'
  System::Free $2
  ; The new bitmap has 24 bits a pixel, so that none of it can be see-through.
  System::Call '*(i 40, i r3, i r4, &i2 1, &i2 24, i 0, i 0, i 0, i 0, i 0, i 0) p .r6'
  System::Call 'gdi32::CreateDIBSection(p 0, p r6, i 0, *p .r7, p 0, i 0) p .r1'
  System::Free $6
  ; A bitmap (0) from a file, as it is (LR_LOADFROMFILE | LR_CREATEDIBSECTION).
  System::Call 'user32::LoadImage(p 0, t R2, i 0, i 0, i 0, i 0x2010) p .r5'
  System::Call '*(i, i, i, i, i2, i2, p) p .r2'
  System::Call 'gdi32::GetObject(p r5, i 24, p r2)'
  System::Call '*$2(i, i .r6, i .r7)'
  System::Free $2

  System::Call 'user32::GetDC(p r0) p .r2'
  System::Call 'gdi32::CreateCompatibleDC(p r2) p .r8'
  System::Call 'gdi32::CreateCompatibleDC(p r2) p .r9'
  System::Call 'user32::ReleaseDC(p r0, p r2)'
  System::Call 'gdi32::SelectObject(p r8, p r5) p .R0'
  System::Call 'gdi32::SelectObject(p r9, p r1) p .R1'
  ; HALFTONE averages the pixels it leaves out.
  System::Call 'gdi32::SetStretchBltMode(p r9, i 4)'
  System::Call 'gdi32::SetBrushOrgEx(p r9, i 0, i 0, p 0)'
  System::Call 'gdi32::StretchBlt(p r9, i 0, i 0, i r3, i r4, p r8, i 0, i 0, i r6, i r7, i 0x00CC0020)'
  System::Call 'gdi32::SelectObject(p r8, p R0)'
  System::Call 'gdi32::SelectObject(p r9, p R1)'
  System::Call 'gdi32::DeleteDC(p r8)'
  System::Call 'gdi32::DeleteDC(p r9)'
  System::Call 'gdi32::DeleteObject(p r5)'
  ; STM_SETIMAGE
  SendMessage $0 0x0172 0 $1

  Pop $R2
  Pop $R1
  Pop $R0
  Pop $9
  Pop $8
  Pop $7
  Pop $6
  Pop $5
  Pop $4
  Pop $3
  Pop $2
  Pop $0
  Exch $1
FunctionEnd

; The picture at the right of the header, which stays for every page.
Function ${PREFIX}SharpHeader
  Push $0
  GetDlgItem $0 $HWNDPARENT 1046
  Push $0
  Push "$PLUGINSDIR\modern-header.bmp"
  Call ${PREFIX}SmoothImage
  Pop $0
  Pop $0
FunctionEnd
!macroend
!insertmacro SmoothImageFunction ""
!insertmacro SmoothImageFunction "un."

; The side picture of the welcome and finish pages. Modern UI frees the bitmap
; kept in its variable when the page is left.
Function SharpWelcome
  Push $mui.WelcomePage.Image
  Push "$PLUGINSDIR\modern-wizard.bmp"
  Call SmoothImage
  ${NSD_FreeImage} $mui.WelcomePage.Image.Bitmap
  Pop $mui.WelcomePage.Image.Bitmap
FunctionEnd

Function SharpFinish
  Push $mui.FinishPage.Image
  Push "$PLUGINSDIR\modern-wizard.bmp"
  Call SmoothImage
  ${NSD_FreeImage} $mui.FinishPage.Image.Bitmap
  Pop $mui.FinishPage.Image.Bitmap
FunctionEnd

; ---- Quitting a running copy ------------------------------------------------

!macro CloseAppFunction PREFIX
; Quits the app running from the folder on the stack.
Function ${PREFIX}CloseApp
  Exch $0
  Push $1
  Push $2
  ; The PowerShell of the system's own architecture, not the 32-bit one that a
  ; 32-bit installer would otherwise start.
  StrCpy $1 "$WINDIR\Sysnative\WindowsPowerShell\v1.0\powershell.exe"
  IfFileExists $1 +2
  StrCpy $1 "$SYSDIR\WindowsPowerShell\v1.0\powershell.exe"
  IfFileExists $1 0 done
  InitPluginsDir
  File "/oname=$PLUGINSDIR\close-app.ps1" "close-app.ps1"
  System::Call 'Kernel32::SetEnvironmentVariable(t "MUSEFLOW_SCRIPT", t "$PLUGINSDIR\close-app.ps1")'
  System::Call 'Kernel32::SetEnvironmentVariable(t "MUSEFLOW_DIR", t r0)'
  IfSilent close
  System::Call 'Kernel32::SetEnvironmentVariable(t "MUSEFLOW_CHECK", t "1")'
  nsExec::Exec '"$1" -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "& ([scriptblock]::Create([IO.File]::ReadAllText($$env:MUSEFLOW_SCRIPT)))"'
  Pop $2
  System::Call 'Kernel32::SetEnvironmentVariable(t "MUSEFLOW_CHECK", t "")'
  StrCmp $2 "2" 0 done
  MessageBox MB_OKCANCEL|MB_ICONEXCLAMATION "MuseFlow is running. Close it to continue?" IDOK close
  Abort
  close:
  nsExec::Exec '"$1" -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "& ([scriptblock]::Create([IO.File]::ReadAllText($$env:MUSEFLOW_SCRIPT)))"'
  Pop $2
  StrCmp $2 "1" 0 done
  MessageBox MB_OK|MB_ICONSTOP "MuseFlow is still running. Quit it, then try again." /SD IDOK
  SetErrorLevel 2
  Quit
  done:
  Pop $2
  Pop $1
  Pop $0
FunctionEnd
!macroend
!insertmacro CloseAppFunction ""
!insertmacro CloseAppFunction "un."

; ---- What is installed ------------------------------------------------------

; A folder that holds other files gets one of MuseFlow's own inside it, so that
; the app's files are kept apart from them.
Function OwnFolder
  Push $0
  ReadRegStr $0 HKCU "${UNINSTALL}" "InstallLocation"
  StrCmp $0 $INSTDIR done
  ${GetFileName} $INSTDIR $0
  StrCmp $0 "${NAME}" done
  ${DirState} $INSTDIR $0
  StrCmp $0 1 0 done
  StrCpy $INSTDIR "$INSTDIR\${NAME}"
  done:
  Pop $0
FunctionEnd

Section "MuseFlow" SecApp
  SectionIn RO
  Call OwnFolder
  Push "$INSTDIR"
  Call CloseApp
  SetOutPath "$INSTDIR"
  File /r /x "museflow-setup-*.exe" /x ".mygo-files" "${STAGE}\*.*"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  WriteRegStr HKCU "${UNINSTALL}" "DisplayName" "${NAME}"
  WriteRegStr HKCU "${UNINSTALL}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL}" "DisplayIcon" "$INSTDIR\${EXE}"
  WriteRegStr HKCU "${UNINSTALL}" "Publisher" "${DEVELOPER}"
  WriteRegStr HKCU "${UNINSTALL}" "URLInfoAbout" "${REPO}"
  WriteRegStr HKCU "${UNINSTALL}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${UNINSTALL}" "EstimatedSize" "$0"
SectionEnd

Section "Start menu shortcut" SecMenu
  SetOutPath "$INSTDIR"
  CreateShortCut "$SMPROGRAMS\${NAME}.lnk" "$INSTDIR\${EXE}"
SectionEnd

Section "Desktop icon" SecDesktop
  SetOutPath "$INSTDIR"
  CreateShortCut "$DESKTOP\${NAME}.lnk" "$INSTDIR\${EXE}"
SectionEnd

Section /o "Start MuseFlow when Windows starts" SecStartup
  WriteRegStr HKCU "${RUN}" "${ID}" '"$INSTDIR\${EXE}" ${LOGINARG}'
  DeleteRegValue HKCU "${APPROVED}" "${ID}"
SectionEnd

; What was left unticked is removed, if an earlier install made it.
Section "-Choices"
  ${IfNot} ${SectionIsSelected} ${SecMenu}
    Delete "$SMPROGRAMS\${NAME}.lnk"
  ${EndIf}
  ${IfNot} ${SectionIsSelected} ${SecDesktop}
    Delete "$DESKTOP\${NAME}.lnk"
  ${EndIf}
  ${IfNot} ${SectionIsSelected} ${SecStartup}
    DeleteRegValue HKCU "${RUN}" "${ID}"
  ${EndIf}

  IfSilent 0 done
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/RELAUNCH" $1
  IfErrors done
  Exec '"$INSTDIR\${EXE}"'
  done:
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecApp} "The app, with FFmpeg, yt-dlp and Deno, which it uses to play music."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecMenu} "Find MuseFlow in the Start menu."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "An icon on your desktop."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecStartup} "MuseFlow opens after you sign in to Windows. You can change this in its settings."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

; Over an earlier install the boxes start as things are now, so that an update
; does not bring back a shortcut that was deleted.
!macro KeepChoice SECTION PRESENT
  ${If} ${PRESENT}
    !insertmacro SelectSection ${SECTION}
  ${Else}
    !insertmacro UnselectSection ${SECTION}
  ${EndIf}
!macroend

Function .onInit
  ReadRegStr $0 HKCU "${UNINSTALL}" "InstallLocation"
  StrCmp $0 "" done
  !insertmacro KeepChoice ${SecMenu} `${FileExists} "$SMPROGRAMS\${NAME}.lnk"`
  !insertmacro KeepChoice ${SecDesktop} `${FileExists} "$DESKTOP\${NAME}.lnk"`
  ReadRegStr $1 HKCU "${RUN}" "${ID}"
  !insertmacro KeepChoice ${SecStartup} `$1 != ""`
  done:
FunctionEnd

; ---- Who makes MuseFlow -----------------------------------------------------

Var Photo
Var NameFont

Function OpenProfile
  Pop $0
  ExecShell "open" "${PROFILE}"
FunctionEnd

Function OpenEmail
  Pop $0
  ExecShell "open" "mailto:${EMAIL}?subject=MuseFlow%20for%20PC"
FunctionEnd

Function OpenRepo
  Pop $0
  ExecShell "open" "${REPO}"
FunctionEnd

Function MakerPage
  !insertmacro MUI_HEADER_TEXT "Who makes MuseFlow" "Thank you for installing it."
  nsDialogs::Create 1018
  Pop $0
  ${If} $0 == error
    Abort
  ${EndIf}

  ${NSD_CreateBitmap} 0 2u 60u 55u ""
  Pop $1
  InitPluginsDir
  File "/oname=$PLUGINSDIR\developer.bmp" "developer.bmp"
  Push $1
  Push "$PLUGINSDIR\developer.bmp"
  Call SmoothImage
  Pop $Photo

  ${NSD_CreateLabel} 72u 2u -72u 14u "${DEVELOPER}"
  Pop $1
  CreateFont $NameFont "Segoe UI" 13 700
  SendMessage $1 ${WM_SETFONT} $NameFont 1

  ${NSD_CreateLabel} 72u 19u -72u 20u "I make MuseFlow on my own, in my spare time. If you enjoy it, a star helps a lot."
  Pop $1

  ${NSD_CreateLink} 72u 42u -72u 10u "github.com/Panduu3163"
  Pop $1
  ${NSD_OnClick} $1 OpenProfile
  ${NSD_CreateLink} 72u 54u -72u 10u "${EMAIL}"
  Pop $1
  ${NSD_OnClick} $1 OpenEmail

  ${NSD_CreateButton} 0 72u 170u 18u "★  Star MuseFlow on GitHub"
  Pop $1
  ${NSD_OnClick} $1 OpenRepo

  ${NSD_CreateLabel} 0 96u 100% 20u "Opens GitHub in your browser. Click Star there; it needs a GitHub account."
  Pop $1

  nsDialogs::Show
  ${NSD_FreeImage} $Photo
FunctionEnd

Function MakerPageLeave
FunctionEnd

; ---- Removing it ------------------------------------------------------------

; Deletes the shortcut on the stack, trying again for 5 s while it is in use:
; Explorer opens a new shortcut a few seconds after it appears.
Function un.DeleteShortcut
  Exch $0
  Push $1
  StrCpy $1 50
  retry:
    ClearErrors
    Delete $0
    IfErrors 0 done
    IntOp $1 $1 - 1
    IntCmp $1 0 done
    Sleep 100
    Goto retry
  done:
  Pop $1
  Pop $0
FunctionEnd

; The library, settings and downloads in %APPDATA%\MuseFlow are the user's and
; stay.
Section "Uninstall"
  Push "$INSTDIR"
  Call un.CloseApp
  Push "$SMPROGRAMS\${NAME}.lnk"
  Call un.DeleteShortcut
  Push "$DESKTOP\${NAME}.lnk"
  Call un.DeleteShortcut
  DeleteRegKey HKCU "${UNINSTALL}"
  DeleteRegValue HKCU "${RUN}" "${ID}"
  DeleteRegValue HKCU "${APPROVED}" "${ID}"
  ; Only what was installed goes. Anything else put in the folder, such as
  ; songs kept there, stays, and the folder with it.
  Delete "$INSTDIR\${EXE}"
  Delete "$INSTDIR\ffmpeg.exe"
  Delete "$INSTDIR\ffprobe.exe"
  ; FFmpeg's libraries, of this version and of any an update replaced.
  Delete "$INSTDIR\av*.dll"
  Delete "$INSTDIR\sw*.dll"
  RMDir /r "$INSTDIR\javascript"
  RMDir /r "$INSTDIR\licences"
  RMDir /r "$INSTDIR\resolver"
  Delete "$INSTDIR\Uninstall.exe"
  ; Removes the folder only when nothing is left in it.
  RMDir "$INSTDIR"
SectionEnd
