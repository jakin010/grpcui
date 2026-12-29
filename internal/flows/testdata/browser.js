// Runs flows with the real functions, cut out of webform.js, and prints what
// they did:
//   node browser.js webform.js scenarios.json
// It is run by TestBrowser, which runs the same with the Go code.
const fs = require("fs"), vm = require("vm");
const [src, input] = process.argv.slice(2).map(p => fs.readFileSync(p, "utf8"));
function cut(from, to, after) {
    const i = src.indexOf(from, after ? src.indexOf(after) : 0), j = src.indexOf(to, i);
    if (i < 0 || j < 0) {
        throw new Error("webform.js has no " + JSON.stringify(i < 0 ? from : to) + "; update browser.js");
    }
    return src.slice(i, j);
}
const code = [
    cut("function isUnset(v)", "const storage = {"),
    cut("function plural(", "\n}\n") + "\n}",
    cut("    function splitService(full)", "    // ----- theme -----"),
    cut("    function scopeRows(key)", "    // Saves the rows of a scope"),
    cut("    function chainAbove(key)", "    // Editable list of {name, value"),
    cut("    function isOneOf(fld)", "    // ----- collapsible sections -----"),
    cut("    function describeType(v)", "\n    }\n") + "\n    }",
    cut("    const fake = (function()", "    function fillWithFakeData()"),
    cut("    const VAR_RE =", "    const ENVIRONMENTS_KEY ="),
    cut("    const globalEnv = ()", "    // A select that inserts"),
    cut("    function substituteMetadata(", "    function warnMissing("),
    cut("    const OPTION_FIELDS = {", "    // ----- device passkeys"),
    cut("    // Does the work of executePasskeyFlow", "    // ----- the flow editor -----"),
    cut("    function passkeyFlowFor(st)", "    // ----- the flow editor -----"),
].join("\n");

class El {
    constructor(tag, attrs, kids) {
        this.tag = tag;
        this.dataset = {};
        this.kids = [];
        this.on = {};
        Object.assign(this, attrs || {});
        this.append(...kids);
    }
    append(...kids) { kids.flat(Infinity).forEach(k => k && this.kids.push(k)); }
    appendChild(k) { this.append(k); }
    replaceChildren(...k) { this.kids = []; this.append(...k); }
    after() {}
    remove() {}
    showModal() {}
    focus() {}
    click() { (this.on.click || (() => {}))({preventDefault() {}}); }
    addEventListener(name, fn) { this.on[name] = fn; }
    all() { return this.kids.flatMap(k => k instanceof El ? [k, ...k.all()] : []); }
}

const ctx = {console, btoa, atob, TextEncoder, URL, performance, setTimeout, clearTimeout, Math: Object.create(Math), El};
vm.createContext(ctx);
vm.runInContext(`
const debug = false, ROOT = new El("root", {}, []), metadataURI = "metadata", invokeURI = "invoke", uploadURI = "upload", window = {location: {origin: "http://x"}};
const schemaCache = new Map();
const state = {service: "", method: "", requestRows: [], skipInherited: new Set(), inheritOff: false};
let mdScopes = {}, defaultMetadata = [], environments = [], activeEnvId = 2, flows = [], passkeys = [], rpcFlows = [], flowSeq = 0;
let sc, trace, replies, answers;
const log = x => trace.push(x);
const h = (tag, attrs, ...kids) => new El(tag, attrs, kids);
const icon = () => new El("icon", {}, []), alertBox = icon, toast = () => {}, updateCurlCommand = toast, codeBlock = icon;
const qsa = () => [];
const passkeysAvailable = () => true, settingsForSending = async () => null;
const historyContext = () => ({}), historyResponseData = () => ({}), addHistory = () => {};
const hasMethod = (s, m) => (s + "." + m) in sc.schemas;
const storage = {getJSON: (k, other) => other, set() {}};
const reloadPasskeys = async () => { passkeys = sc.passkeys || []; };
// answers go where the form would be
function qs(sel, root) {
    if (sel === "input[type=radio]:checked") {
        return root.all().find(x => x.type === "radio" && x.checked);
    }
    if (sel !== ".pk-step-json") {
        return new El("x", {}, []);
    }
    return {appendChild(form) {
        const inputs = form.all().filter(x => x.tag === "input");
        const picker = inputs.find(x => x.type === "file");
        if (picker) {
            log({ask: form.all().find(x => x.class === "dlg-label").text, options: null, file: true});
            picker.files = [answers.shift()];
            setTimeout(() => picker.files[0] ? form.on.submit({preventDefault() {}}) : form.all().find(x => x.class === "btn btn-ghost btn-sm").click(), 0);
            return;
        }
        const list = form.all().filter(x => x.class && String(x.class).includes("flow-input-choice"));
        const first = x => x.kids[1].kids[0].text;
        log({ask: form.all().find(x => x.class === "dlg-label").text, options: list.length ? list.map(first) : null});
        const a = answers.shift();
        setTimeout(() => {
            if (a === undefined || a === null) {
                form.all().find(x => x.class === "btn btn-ghost btn-sm").click();
                return;
            }
            if (list.length) {
                inputs.forEach((x, i) => { x.checked = i === a; });
            } else {
                inputs[0].value = a;
            }
            form.on.submit({preventDefault() {}});
        }, 0);
    }};
}
const choosePasskey = async cands => {
    log({choose: cands.map(c => c.id)});
    const a = answers.shift();
    return cands.find(c => c.id === a) || null;
};
// no row of a flow that uploads may show this
const checkShown = (...shown) => JSON.stringify(shown).includes("SIGSIG") && log({leak: shown});
const stepRow = title => ({el: new El("li", {}, []), add: checkShown, set(state, ...shown) {
    checkShown(shown);
    this.el.dataset.state = state;
    const m = /^(\\d+)\\. /.exec(title);
    if (m && !["pending", "running", "waiting"].includes(state)) {
        log({step: Number(m[1]), state: state});
    }
}});
const passkeySteps = () => ({begin: stepRow(""), sign: stepRow(""), finish: stepRow(""), save: stepRow("")});
const setVariable = async (where, name, value, secret) => { log(Object.assign({set: name, value: value, to: where}, sc.uploads.length ? {secret: !!secret} : {})); return where; };
const useVarAsHeader = async (name, prefix, v) => {
    const rows = scopeRows("global").filter(r => r.name.toLowerCase() !== name.toLowerCase());
    mdScopes.global = rows.concat([{name: name, value: prefix + "{{" + v + "}}", enabled: true}]);
};
async function api(uri, opts) {
    if (uri === "upload/check") {
        return {listed: true, origin: "http://x"};
    }
    if (uri.startsWith("metadata")) {
        return sc.schemas[decodeURIComponent(uri.split("=")[1])];
    }
    const method = uri.slice(uri.indexOf("/") + 1);
    log({call: method, data: opts.body.data[0], headers: opts.body.metadata.map(m => [m.name, m.value])});
    const list = replies[method] || [];
    const r = (list.length > 1 ? list.shift() : list[0]) || {message: {}};
    return {headers: r.headers || [], trailers: r.trailers || [], error: r.error || null,
        responses: r.error ? [] : [{message: r.message}]};
}
async function storageAPI(path, opts) {
    const b = (opts && opts.body) || {};
    if (path === "/passkeys/create" || path === "/passkeys/sign") {
        const login = path === "/passkeys/sign";
        log({[login ? "sign" : "create"]: b.options, origin: b.origin, id: b.id || 0});
        return {passkey: {id: login ? b.id : 99, rpId: "r", credentialId: "c"}, credential: sc.credential};
    }
    log({passkey: (opts || {}).method + " " + path});
}
${code}
fileSums = async () => ({sha256: "s", sha256_base64: "sb", md5: "m", md5_base64: "mb"});
sendFile = async (spec, file) => {
    log({upload: spec.method + " " + spec.url, file: file.name, from: spec.headersFrom, headers: spec.headers.map(m => [m.name, m.value])});
    const r = sc.uploads.shift();
    return {error: r.error, code: r.code, message: r.message || undefined, raw: {headers: r.headers || [], trailers: []}};
};
this.run = async s => {
    sc = Object.assign({}, s, {uploads: (s.uploads || []).slice()}); trace = []; replies = JSON.parse(JSON.stringify(s.replies || {})); answers = (s.answers || []).slice();
    mdScopes = JSON.parse(JSON.stringify(s.scopes || {}));
    environments = [{id: 1, global: true, vars: []}, {id: 2, name: "dev", vars: s.vars || []}];
    flows = s.passkeyFlows || [];
    schemaCache.clear();
    const end = await runRpcFlow({id: 1, name: "f", flow: s.flow});
    log({end: end.kind, text: end.text || "", detail: end.detail || ""});
    return trace;
};
this.violations = (v, inError) => findViolations(v, inError);
this.hideQueries = hideQueries;
this.hideQuery = hideQuery;
`, ctx);
(async () => {
    const f = JSON.parse(input);
    const out = {traces: [], violations: f.violations.map(v => ctx.violations(v.value, v.inError)),
        addresses: f.addresses.flatMap(a => [ctx.hideQueries(a, false), ctx.hideQueries(a, true), ctx.hideQuery(a)])};
    for (const s of f.scenarios) {
        out.traces.push(await ctx.run(Object.assign({schemas: f.schemas}, s)));
    }
    console.log(JSON.stringify(out));
})().catch(e => {
    console.error(e);
    process.exit(1);
});
