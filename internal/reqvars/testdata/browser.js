// Runs the fixtures against the real functions, cut out of webform.js:
//   node browser.js webform.js substitution.json headers.json
const fs = require("fs"), vm = require("vm");
const [src, subst, headers] = process.argv.slice(2).map(p => fs.readFileSync(p, "utf8"));
function cut(from, to) {
    const i = src.indexOf(from), j = src.indexOf(to, i);
    if (i < 0 || j < 0) {
        throw new Error("webform.js has no " + JSON.stringify(i < 0 ? from : to) + "; update browser.js");
    }
    return src.slice(i, j);
}
const code = [
    cut("function isUnset(v)", "const storage = {"),
    cut("    function splitService(full)", "    // ----- theme -----"),
    cut("    function scopeRows(key)", "    // Saves the rows of a scope"),
    cut("    function chainAbove(key)", "    // Editable list of {name, value"),
    cut("    const fake = (function()", "    function fillWithFakeData()"),
    cut("    const VAR_RE =", "    const ENVIRONMENTS_KEY ="),
    cut("    const globalEnv = ()", "    // A select that inserts"),
    cut("    function substituteMetadata(", "    function warnMissing("),
].join("\n");
const ctx = {console, btoa, Math: Object.create(Math)};
vm.createContext(ctx);
vm.runInContext(`let mdScopes = {}, defaultMetadata = [], environments = [], activeEnvId = 2;
const state = {service: "a.b.Svc", method: "M", requestRows: [], skipInherited: new Set(), inheritOff: false};
${code}
this.T = {
    substitute, substituteMetadata, resolveVars, effectiveMetadata,
    envs(global, dev) { environments = [{id: 1, global: true, vars: global}, {id: 2, vars: dev}]; },
    headers(c) {
        mdScopes = c.scopes || {}; defaultMetadata = c.defaults || [];
        state.requestRows = c.request || []; state.skipInherited = new Set(c.skip || []);
    },
};`, ctx);
const T = ctx.T;
let failed = 0;
function check(what, got, want) {
    if (JSON.stringify(got) !== JSON.stringify(want)) {
        failed++;
        console.log(what + ": got " + JSON.stringify(got) + ", want " + JSON.stringify(want));
    }
}
const f = JSON.parse(subst);
T.envs(...f.envs);
for (const c of f.cases) {
    const missing = new Set();
    check(JSON.stringify(c.input), T.substitute(c.input, T.resolveVars(), missing), c.output);
    check(JSON.stringify(c.input) + " missing", [...missing], c.missing);
}
check("header with a JSON value", T.substituteMetadata([{name: "x-{{k}}", value: "{{arr}}"}], T.resolveVars(), new Set()),
    [{name: "x-key", value: " \n[1,2]"}]);
for (const c of JSON.parse(headers)) {
    T.headers(c);
    check(c.name, T.effectiveMetadata().map(m => [m.name, m.value]), c.sent);
}
console.log(f.cases.length + " substitutions checked, " + failed + " failures");
process.exit(failed ? 1 : 0);
