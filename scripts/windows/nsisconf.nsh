; MyGo reads installerInclude after declaring the pages. NSIS reads this
; project-local config beforehand, so we can add a first page without
; modifying MyGo or replacing its install, finish and uninstall sections.
!define MUI_INSERT_NSISCONF
!macro MUI_NSISCONF
  Page custom OneClickPage
  !define MUI_PAGE_CUSTOMFUNCTION_PRE BeforeDirectory
  !define MUI_WELCOMEFINISHPAGE_BITMAP "$%NSISCONFDIR%\finish.bmp"
!macroend
