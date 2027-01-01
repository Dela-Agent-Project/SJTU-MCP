// Typed RPC bridge wrapper over MyGO's injected window.mygo runtime.

function call(method, ...args) {
  return window.mygo.call(`API.${method}`, ...args);
}

export const api = {
  meta: () => call("Meta"),
  checkAll: () => call("CheckAll"),
  checkOne: (service) => call("CheckOne", service),
  loginJAccount: (service, role) => call("LoginJAccount", service, role),
  loginToken: (service, token) => call("LoginToken", service, token),
  startShuiyuanAuth: () => call("StartShuiyuanAuth"),
  completeShuiyuanAuth: (cipher) => call("CompleteShuiyuanAuth", cipher),
  loginMail: (address, password) => call("LoginMail", address, password),
  logout: (service, revoke = false) => call("Logout", service, revoke),
  listAgents: () => call("ListAgents"),
  importAgents: (names, scope) => call("ImportAgents", names, scope),
  searchDirectory: (query) => call("SearchDirectory", query),
  runDoctor: () => call("RunDoctor"),
  setWindowButtonsTheme: (theme) => call("SetWindowButtonsTheme", theme),
  setZoom: (factor) => call("SetZoom", factor),
  getZoom: () => call("GetZoom"),
  checkUpdate: () => call("CheckUpdate"),
  installUpdate: () => call("InstallUpdate"),
  restartUpdated: () => call("RestartUpdated"),
  openWebsite: () => call("OpenWebsite"),
  openExternal: (url) => call("OpenExternal", url),
  onOpenTab: (fn) => window.mygo.on("sjtu:open-tab", fn),
  onLoginProgress: (fn) => window.mygo.on("sjtu:login-progress", fn),
};
