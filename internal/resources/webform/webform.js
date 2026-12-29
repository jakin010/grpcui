/*
 * gRPC UI web form.
 *
 * Plain JavaScript with no dependencies. The page markup comes from
 * webform-template.html, which calls window.initGRPCForm(config).
 *
 * Sections:
 *   1. Helpers and small UI pieces (icons, tabs, tooltip, toast, dialog,
 *      sheet, menu, JSON highlighting)
 *   2. initGRPCForm: sidebar, metadata scopes, request form, invoke,
 *      response, history, saved requests, passkey flows, examples
 */
(function() {
"use strict";

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

const SVG_NS = "http://www.w3.org/2000/svg";

// Icon paths in the style of lucide (24x24, stroke based).
const ICONS = {
    "panel-left": '<rect x="3" y="3" width="18" height="18" rx="2"/><path d="M9 3v18"/>',
    "layers": '<path d="m12 2 10 5-10 5L2 7l10-5z"/><path d="m2 17 10 5 10-5"/><path d="m2 12 10 5 10-5"/>',
    "clock": '<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>',
    "play": '<path d="M6 3l14 9-14 9V3z"/>',
    "refresh": '<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/>',
    "square": '<rect x="5" y="5" width="14" height="14" rx="2"/>',
    "arrow-up": '<path d="M12 19V5"/><path d="m5 12 7-7 7 7"/>',
    "arrow-down": '<path d="M12 5v14"/><path d="m19 12-7 7-7-7"/>',
    "wand": '<path d="m21.64 3.64-1.28-1.28a1.21 1.21 0 0 0-1.72 0L2.36 18.64a1.21 1.21 0 0 0 0 1.72l1.28 1.28a1.2 1.2 0 0 0 1.72 0L21.64 5.36a1.2 1.2 0 0 0 0-1.72"/><path d="m14 7 3 3"/><path d="M5 6v4"/><path d="M19 14v4"/><path d="M10 2v2"/><path d="M7 8H3"/><path d="M21 16h-4"/><path d="M11 3H9"/>',
    "history": '<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l4 2"/>',
    "sun": '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>',
    "moon": '<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>',
    "monitor": '<rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8M12 17v4"/>',
    "search": '<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>',
    "globe": '<circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>',
    "chevron-down": '<path d="m6 9 6 6 6-6"/>',
    "chevron-right": '<path d="m9 18 6-6-6-6"/>',
    "package": '<path d="m7.5 4.27 9 5.15"/><path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z"/><path d="m3.3 7 8.7 5 8.7-5"/><path d="M12 22V12"/>',
    "server": '<rect x="2" y="2" width="20" height="8" rx="2"/><rect x="2" y="14" width="20" height="8" rx="2"/><path d="M6 6h.01M6 18h.01"/>',
    "tag": '<path d="M12.59 2.59A2 2 0 0 0 11.17 2H4a2 2 0 0 0-2 2v7.17a2 2 0 0 0 .59 1.42l8.7 8.7a2.43 2.43 0 0 0 3.42 0l6.58-6.58a2.43 2.43 0 0 0 0-3.42z"/><circle cx="7.5" cy="7.5" r=".5" fill="currentColor"/>',
    "copy": '<rect x="8" y="8" width="14" height="14" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>',
    "check": '<path d="M20 6 9 17l-5-5"/>',
    "x": '<path d="M18 6 6 18M6 6l12 12"/>',
    "plus": '<path d="M5 12h14M12 5v14"/>',
    "trash": '<path d="M3 6h18M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2"/>',
    "download": '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/>',
    "upload": '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m17 8-5-5-5 5"/><path d="M12 3v12"/>',
    "info": '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>',
    "alert": '<circle cx="12" cy="12" r="10"/><path d="M12 8v4M12 16h.01"/>',
    "check-circle": '<circle cx="12" cy="12" r="10"/><path d="m9 12 2 2 4-4"/>',
    "loader": '<path d="M21 12a9 9 0 1 1-6.22-8.56"/>',
    "braces": '<path d="M8 3H7a2 2 0 0 0-2 2v5a2 2 0 0 1-2 2 2 2 0 0 1 2 2v5c0 1.1.9 2 2 2h1"/><path d="M16 21h1a2 2 0 0 0 2-2v-5c0-1.1.9-2 2-2a2 2 0 0 1-2-2V5a2 2 0 0 0-2-2h-1"/>',
    "send": '<path d="m22 2-7 20-4-9-9-4Z"/><path d="M22 2 11 13"/>',
    "dot": '<circle cx="12" cy="12" r="1"/>',
    "bot": '<path d="M12 8V4H8"/><rect x="4" y="8" width="16" height="12" rx="2"/><path d="M2 14h2M20 14h2M15 13v2M9 13v2"/>',
    "bookmark": '<path d="m19 21-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v16z"/>',
    "pencil": '<path d="M17 3a2.85 2.83 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z"/>',
    "flow": '<rect x="3" y="3" width="8" height="8" rx="2"/><path d="M7 11v4a2 2 0 0 0 2 2h4"/><rect x="13" y="13" width="8" height="8" rx="2"/>',
    "key": '<path d="M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z"/><circle cx="16.5" cy="7.5" r=".5" fill="currentColor"/>',
};

function icon(name, size, cls) {
    const svg = document.createElementNS(SVG_NS, "svg");
    const s = String(size || 16);
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("width", s);
    svg.setAttribute("height", s);
    svg.setAttribute("fill", "none");
    svg.setAttribute("stroke", "currentColor");
    svg.setAttribute("stroke-width", "2");
    svg.setAttribute("stroke-linecap", "round");
    svg.setAttribute("stroke-linejoin", "round");
    svg.setAttribute("aria-hidden", "true");
    svg.setAttribute("class", "icon" + (cls ? " " + cls : ""));
    svg.innerHTML = ICONS[name] || "";
    return svg;
}

// Properties that must be set on the element rather than as attributes.
const PROPS = new Set(["value", "checked", "disabled", "selected", "indeterminate"]);

// h creates an element: h("div", {class: "x", onclick: fn}, child, "text", ...)
function h(tag, attrs) {
    const el = document.createElement(tag);
    if (attrs) {
        for (const k of Object.keys(attrs)) {
            const v = attrs[k];
            if (v === undefined || v === null || v === false) {
                continue;
            }
            if (k === "class") {
                el.className = v;
            } else if (k === "text") {
                el.textContent = v;
            } else if (k === "dataset") {
                Object.assign(el.dataset, v);
            } else if (k === "style" && typeof v === "object") {
                Object.assign(el.style, v);
            } else if (k.startsWith("on") && typeof v === "function") {
                el.addEventListener(k.slice(2).toLowerCase(), v);
            } else if (PROPS.has(k)) {
                el[k] = v;
            } else {
                el.setAttribute(k, v === true ? "" : String(v));
            }
        }
    }
    for (let i = 2; i < arguments.length; i++) {
        appendChildren(el, arguments[i]);
    }
    return el;
}

function appendChildren(el, child) {
    if (child === undefined || child === null || child === false) {
        return;
    }
    if (Array.isArray(child)) {
        child.forEach(c => appendChildren(el, c));
    } else if (child instanceof Node) {
        el.appendChild(child);
    } else {
        el.appendChild(document.createTextNode(String(child)));
    }
}

function qs(sel, root) {
    return (root || document).querySelector(sel);
}

function qsa(sel, root) {
    return Array.from((root || document).querySelectorAll(sel));
}

function isUnset(v) {
    return v === null || v === undefined;
}

const storage = {
    get(key) {
        try {
            return localStorage.getItem(key);
        } catch (e) {
            return null;
        }
    },
    set(key, value) {
        try {
            localStorage.setItem(key, value);
            return true;
        } catch (e) {
            return false;
        }
    },
    getJSON(key, fallback) {
        const s = this.get(key);
        if (!s) {
            return fallback;
        }
        try {
            return JSON.parse(s);
        } catch (e) {
            return fallback;
        }
    },
    setJSON(key, value) {
        return this.set(key, JSON.stringify(value));
    },
    remove(key) {
        try {
            localStorage.removeItem(key);
        } catch (e) {
            // there is nothing to remove
        }
    },
};

const IS_MAC = /Mac|iPhone|iPad|iPod/.test(navigator.platform || navigator.userAgent || "");

function plural(n, word) {
    return n + " " + word + (n === 1 ? "" : "s");
}

function formatDuration(ms) {
    if (!isFinite(ms)) {
        return "";
    }
    if (ms < 10) {
        return ms.toFixed(1) + " ms";
    }
    if (ms < 1000) {
        return Math.round(ms) + " ms";
    }
    return (ms / 1000).toFixed(2) + " s";
}

function formatTime(iso) {
    const d = new Date(iso);
    if (!isFinite(d.getTime())) {
        return "";
    }
    const sameDay = d.toDateString() === new Date().toDateString();
    return sameDay
        ? d.toLocaleTimeString(undefined, {hour: "2-digit", minute: "2-digit", second: "2-digit"})
        : d.toLocaleString(undefined, {month: "short", day: "numeric", hour: "2-digit", minute: "2-digit"});
}

// Quotes a string for a POSIX shell, unless it is obviously safe.
function shellQuote(s) {
    if (/^[A-Za-z0-9_\-.:/@=,+]+$/.test(s)) {
        return s;
    }
    return "'" + s.replace(/'/g, "'\\''") + "'";
}

// Removes the common leading whitespace from every line.
function dedent(text) {
    const lines = text.replace(/\s+$/, "").split("\n");
    let min = Infinity;
    for (const line of lines) {
        if (line.trim() === "") {
            continue;
        }
        min = Math.min(min, line.match(/^[ \t]*/)[0].length);
    }
    if (!isFinite(min) || min === 0) {
        return lines.join("\n");
    }
    return lines.map(l => l.slice(min)).join("\n");
}

async function copyText(text) {
    try {
        await navigator.clipboard.writeText(text);
        return true;
    } catch (e) {
        // Clipboard API needs a secure context; fall back to execCommand.
        const ta = h("textarea", {style: {position: "fixed", opacity: "0", top: "0", left: "0"}});
        ta.value = text;
        (document.querySelector("dialog[open]") || document.body).appendChild(ta);
        ta.select();
        let ok = false;
        try {
            ok = document.execCommand("copy");
        } catch (e2) {
            ok = false;
        }
        ta.remove();
        return ok;
    }
}

// Renders JSON text with syntax colouring. Returns a DocumentFragment.
function highlightJSON(text) {
    const frag = document.createDocumentFragment();
    const re = /("(?:\\u[a-fA-F0-9]{4}|\\[^u]|[^\\"])*")(\s*:)?|\b(true|false|null)\b|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)/g;
    let last = 0;
    let m;
    while ((m = re.exec(text)) !== null) {
        if (m.index > last) {
            frag.appendChild(document.createTextNode(text.slice(last, m.index)));
        }
        let cls;
        if (m[1] !== undefined) {
            cls = m[2] ? "json-key" : "json-string";
        } else if (m[3] !== undefined) {
            cls = "json-literal";
        } else {
            cls = "json-number";
        }
        if (cls === "json-key") {
            frag.appendChild(h("span", {class: cls, text: m[1]}));
            frag.appendChild(document.createTextNode(m[2]));
        } else {
            frag.appendChild(h("span", {class: cls, text: m[0]}));
        }
        last = re.lastIndex;
    }
    if (last < text.length) {
        frag.appendChild(document.createTextNode(text.slice(last)));
    }
    return frag;
}

// Makes characters visible that don't show, or that change how the text
// around them shows. Use it for text that someone may want to mislead with.
function showHidden(text) {
    return String(text).replace(/(?![ \t\n])[\p{Cc}\p{Cf}\p{Cs}\p{Zs}\p{Zl}\p{Zp}\p{Default_Ignorable_Code_Point}\u2800]/gu,
        c => Array.from({length: c.length}, (_, i) => "\\u" + c.charCodeAt(i).toString(16).padStart(4, "0").toUpperCase()).join(""));
}

function codeBlock(value) {
    const text = typeof value === "string" ? value : JSON.stringify(value, null, 2);
    const pre = h("pre", {class: "code"});
    pre.appendChild(highlightJSON(text === undefined ? "undefined" : text));
    return pre;
}

function kvTable(rows, emptyText) {
    if (!rows || rows.length === 0) {
        return h("p", {class: "muted text-sm", text: emptyText});
    }
    const table = h("table", {class: "kv-table"});
    for (const r of rows) {
        table.appendChild(h("tr", null, h("th", {text: r.name}), h("td", {text: r.value})));
    }
    return h("div", {class: "kv-wrap"}, table);
}

// ---------------------------------------------------------------------------
// UI pieces. They attach to ROOT (the .grpcui element) so its styles apply.
// ---------------------------------------------------------------------------

let ROOT = null;

// Elements in the browser's top layer (open modal dialogs) cover everything
// else, so floating things are placed inside the topmost open dialog.
function overlayHost() {
    const open = qsa("dialog[open]", ROOT);
    return open.length ? open[open.length - 1] : ROOT;
}

const tooltip = (function() {
    let el = null;
    let current = null;
    let timer = 0;

    function show(target) {
        const text = target.getAttribute("data-tooltip");
        if (!text || !target.isConnected) {
            return;
        }
        if (!el) {
            el = h("div", {class: "tooltip", role: "tooltip"});
        }
        const host = target.closest("dialog") || ROOT;
        if (el.parentNode !== host) {
            host.appendChild(el);
        }
        el.textContent = text;
        el.classList.toggle("mono", target.hasAttribute("data-tooltip-mono"));
        el.style.left = "0px";
        el.style.top = "0px";
        const r = target.getBoundingClientRect();
        const tr = el.getBoundingClientRect();
        let top = r.bottom + 6;
        if (top + tr.height > window.innerHeight - 8) {
            top = Math.max(8, r.top - tr.height - 6);
        }
        let left = r.left + r.width / 2 - tr.width / 2;
        left = Math.max(8, Math.min(left, window.innerWidth - tr.width - 8));
        el.style.left = left + "px";
        el.style.top = top + "px";
        el.classList.add("open");
    }

    function hide() {
        clearTimeout(timer);
        current = null;
        if (el) {
            el.classList.remove("open");
        }
    }

    function init(root) {
        root.addEventListener("mouseover", e => {
            const t = e.target.closest && e.target.closest("[data-tooltip]");
            if (t === current) {
                return;
            }
            hide();
            if (t) {
                current = t;
                timer = setTimeout(() => show(t), 400);
            }
        });
        root.addEventListener("mouseleave", hide);
        root.addEventListener("focusin", e => {
            const t = e.target.closest && e.target.closest("[data-tooltip]");
            hide();
            if (t && t.matches(":focus-visible")) {
                current = t;
                timer = setTimeout(() => show(t), 300);
            }
        });
        root.addEventListener("focusout", hide);
        root.addEventListener("mousedown", hide, true);
        root.addEventListener("keydown", e => {
            if (e.key === "Escape") {
                hide();
            }
        });
        window.addEventListener("scroll", hide, true);
    }

    return {init, hide};
})();

function toast(title, opts) {
    opts = opts || {};
    const variant = opts.variant || "default";
    let region = qs(".toast-region", ROOT);
    if (!region) {
        region = h("div", {class: "toast-region"});
        if (region.showPopover) {
            region.setAttribute("popover", "manual");
        }
    }
    // With the popover API the region sits in the top layer, above dialogs,
    // so it can live at the root and outlive any dialog that is closing.
    const host = region.showPopover ? ROOT : overlayHost();
    if (region.parentNode !== host) {
        host.appendChild(region);
    }
    if (region.showPopover) {
        // Re-showing moves the region to the top of the top layer, above any dialog.
        try {
            if (region.matches(":popover-open")) {
                region.hidePopover();
            }
            region.showPopover();
        } catch (e) {
            // ignore: popover API quirks should never break a toast
        }
    }
    const iconName = variant === "error" ? "alert" : variant === "success" ? "check-circle" : "info";
    const closeBtn = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Dismiss"}, icon("x", 14));
    const el = h("div", {class: "toast toast-" + variant, role: variant === "error" ? "alert" : "status"},
        icon(iconName, 16),
        h("div", {class: "toast-content"},
            h("div", {class: "toast-title", text: title}),
            opts.description ? h("div", {class: "toast-desc", text: opts.description}) : null),
        closeBtn);
    region.appendChild(el);
    while (region.children.length > 4) {
        region.firstChild.remove();
    }
    requestAnimationFrame(() => el.classList.add("open"));
    let timer = setTimeout(close, opts.duration || (variant === "error" ? 7000 : 3000));
    el.addEventListener("mouseenter", () => clearTimeout(timer));
    el.addEventListener("mouseleave", () => {
        timer = setTimeout(close, 2000);
    });
    closeBtn.addEventListener("click", close);

    function close() {
        clearTimeout(timer);
        el.classList.remove("open");
        setTimeout(() => {
            el.remove();
            if (region.children.length === 0 && region.hidePopover) {
                try {
                    region.hidePopover();
                } catch (e) {
                    // ignore
                }
            }
        }, 220);
    }
}

// Shows a modal confirmation. Resolves to true if confirmed.
function confirmDialog(opts) {
    return new Promise(resolve => {
        const cancel = h("button", {type: "button", class: "btn btn-outline btn-sm"}, opts.cancelLabel || "Cancel");
        const ok = h("button", {type: "button", class: "btn btn-sm " + (opts.destructive ? "btn-destructive" : "btn-primary")}, opts.confirmLabel || "Continue");
        const dlg = h("dialog", {class: "dialog", role: "alertdialog", "aria-labelledby": "gu-dialog-title"},
            h("h2", {class: "dialog-title", id: "gu-dialog-title", text: opts.title}),
            opts.description ? h("p", {class: "dialog-desc", text: opts.description}) : null,
            h("div", {class: "dialog-actions"}, cancel, ok));
        let result = false;
        cancel.addEventListener("click", () => dlg.close());
        ok.addEventListener("click", () => {
            result = true;
            dlg.close();
        });
        dlg.addEventListener("close", () => {
            dlg.remove();
            resolve(result);
        });
        ROOT.appendChild(dlg);
        dlg.showModal();
        cancel.focus();
    });
}

// A modal dialog with a form. opts: {title, description, body (nodes),
// submitLabel, className, onReady({submit, error}), onSubmit: async () => false to stay
// open; throwing shows the error in the dialog}. Resolves true if submitted.
function openFormDialog(opts) {
    return new Promise(resolve => {
        const cancel = h("button", {type: "button", class: "btn btn-outline btn-sm"}, "Cancel");
        const submit = h("button", {type: "submit", class: "btn btn-sm " + (opts.destructive ? "btn-destructive" : "btn-primary")}, opts.submitLabel || "Save");
        const error = h("p", {class: "dialog-error", role: "alert"});
        error.hidden = true;
        const form = h("form", {class: "dialog-form", novalidate: true},
            h("h2", {class: "dialog-title", text: opts.title}),
            opts.description ? h("p", {class: "dialog-desc", text: opts.description}) : null,
            h("div", {class: "dialog-fields"}, opts.body),
            error,
            h("div", {class: "dialog-actions"}, cancel, submit));
        const dlg = h("dialog", {class: "dialog" + (opts.className ? " " + opts.className : ""), "aria-label": opts.title}, form);
        let result = false;
        cancel.addEventListener("click", () => dlg.close());
        form.addEventListener("submit", async e => {
            e.preventDefault();
            submit.disabled = true;
            error.hidden = true;
            try {
                const keepOpen = (await opts.onSubmit()) === false;
                if (!keepOpen) {
                    result = true;
                    dlg.close();
                }
            } catch (err) {
                error.textContent = err && err.message ? err.message : String(err);
                error.hidden = false;
            } finally {
                submit.disabled = false;
            }
        });
        dlg.addEventListener("close", () => {
            dlg.remove();
            resolve(result);
        });
        ROOT.appendChild(dlg);
        dlg.showModal();
        if (opts.onReady) {
            opts.onReady({submit: submit, error: error});
        }
        const first = form.querySelector("input:not([type=radio]):not([type=checkbox]), textarea");
        if (first) {
            first.focus();
        }
    });
}

// A labelled text input or textarea for dialogs.
function dialogField(label, attrs) {
    attrs = attrs || {};
    const input = attrs.multiline
        ? h("textarea", {class: "input input-sm", rows: "2", placeholder: attrs.placeholder || ""})
        : h("input", {type: "text", class: "input input-sm", placeholder: attrs.placeholder || "", autocomplete: "off"});
    input.value = attrs.value || "";
    return {el: h("label", {class: "dlg-field"}, h("span", {class: "dlg-label", text: label}), input), input: input};
}

// A side panel that slides in from the right (shadcn "Sheet").
let currentSheet = null;

function openSheet(opts) {
    closeSheet();
    const title = h("h2", {class: "sheet-title", text: opts.title});
    const desc = h("p", {class: "sheet-desc", text: opts.description || ""});
    desc.hidden = !opts.description;
    const closeBtn = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-sm", "aria-label": "Close"}, icon("x"));
    const body = h("div", {class: "sheet-body"}, opts.body);
    const dlg = h("dialog", {class: "sheet", "aria-label": opts.title},
        h("div", {class: "sheet-head"}, h("div", {class: "sheet-titles"}, title, desc), closeBtn),
        body,
        opts.footer ? h("div", {class: "sheet-foot"}, opts.footer) : null);
    const sheet = {
        dlg: dlg,
        body: body,
        setTitle(t) {
            title.textContent = t;
            dlg.setAttribute("aria-label", t);
        },
        setDescription(d) {
            desc.textContent = d || "";
            desc.hidden = !d;
        },
        close() {
            if (dlg.open) {
                dlg.close();
            }
        },
    };
    closeBtn.addEventListener("click", () => sheet.close());
    // A click on the backdrop targets the dialog element itself.
    dlg.addEventListener("mousedown", e => {
        if (e.target === dlg) {
            sheet.close();
        }
    });
    dlg.addEventListener("close", () => {
        dlg.remove();
        tooltip.hide();
        if (currentSheet === sheet) {
            currentSheet = null;
        }
        if (opts.onClose) {
            opts.onClose();
        }
    });
    currentSheet = sheet;
    ROOT.appendChild(dlg);
    dlg.showModal();
    if (opts.initialFocus) {
        opts.initialFocus.focus();
    }
    return sheet;
}

function closeSheet() {
    if (currentSheet) {
        currentSheet.close();
    }
}

// A small dropdown menu anchored to a button.
// items: [{label, description, checked, icon, onSelect}]
function openMenu(anchor, items, opts) {
    opts = opts || {};
    const menu = h("div", {class: "menu", role: "menu"});
    const usePopover = typeof menu.showPopover === "function";
    if (usePopover) {
        menu.setAttribute("popover", "auto");
    }
    const buttons = [];
    for (const item of items) {
        if (item.separator) {
            menu.appendChild(h("div", {class: "menu-separator", role: "separator"}));
            continue;
        }
        if (item.heading) {
            menu.appendChild(h("div", {class: "menu-heading", text: item.heading}));
            continue;
        }
        const btn = h("button", {type: "button", class: "menu-item", role: item.icon && !item.checked ? "menuitem" : "menuitemradio", "aria-checked": item.checked ? "true" : "false"},
            h("span", {class: "menu-check"}, item.checked ? icon("check", 14) : (item.icon ? icon(item.icon, 14) : null)),
            h("span", {class: "menu-text"},
                h("span", {text: item.label}),
                item.description ? h("span", {class: "menu-desc", text: item.description}) : null));
        btn.addEventListener("click", () => {
            close();
            item.onSelect();
        });
        buttons.push(btn);
        menu.appendChild(btn);
    }
    menu.addEventListener("keydown", e => {
        const i = buttons.indexOf(document.activeElement);
        if (e.key === "ArrowDown") {
            e.preventDefault();
            buttons[(i + 1) % buttons.length].focus();
        } else if (e.key === "ArrowUp") {
            e.preventDefault();
            buttons[(i - 1 + buttons.length) % buttons.length].focus();
        } else if (e.key === "Escape" && !usePopover) {
            close();
        } else if (e.key === "Tab") {
            close();
        }
    });

    let closed = false;
    function close() {
        if (closed) {
            return;
        }
        closed = true;
        if (usePopover && menu.matches(":popover-open")) {
            menu.hidePopover();
        }
        menu.remove();
        document.removeEventListener("mousedown", outside, true);
        anchor.setAttribute("aria-expanded", "false");
        anchor.focus();
    }
    function outside(e) {
        if (!menu.contains(e.target) && !anchor.contains(e.target)) {
            close();
        }
    }

    overlayHost().appendChild(menu);
    if (usePopover) {
        menu.addEventListener("toggle", e => {
            if (e.newState === "closed") {
                close();
            }
        });
        menu.showPopover();
    } else {
        document.addEventListener("mousedown", outside, true);
    }
    anchor.setAttribute("aria-expanded", "true");
    const r = anchor.getBoundingClientRect();
    const mr = menu.getBoundingClientRect();
    let left = opts.align === "end" ? r.right - mr.width : r.left;
    left = Math.max(8, Math.min(left, window.innerWidth - mr.width - 8));
    let top = r.bottom + 6;
    if (top + mr.height > window.innerHeight - 8) {
        top = Math.max(8, r.top - mr.height - 6);
    }
    menu.style.left = left + "px";
    menu.style.top = top + "px";
    const checked = buttons.find(b => b.getAttribute("aria-checked") === "true");
    (checked || buttons[0]).focus();
}

// Wires up a tab list. Panels are found in panelRoot by data-panel.
function createTabs(list, panelRoot, opts) {
    opts = opts || {};
    const tabs = qsa("[role=tab]", list);
    let active = null;
    for (const t of tabs) {
        const name = t.dataset.tab;
        const panel = qs('[data-panel="' + name + '"]', panelRoot);
        t.id = list.id + "-" + name;
        if (panel) {
            panel.id = t.id + "-panel";
            t.setAttribute("aria-controls", panel.id);
            panel.setAttribute("aria-labelledby", t.id);
        }
        if (t.getAttribute("aria-selected") === "true") {
            active = name;
        }
        t.addEventListener("click", () => select(name));
    }
    if (!active && tabs.length) {
        active = tabs[0].dataset.tab;
    }
    apply();

    list.addEventListener("keydown", e => {
        const i = tabs.findIndex(t => t.dataset.tab === active);
        let next = -1;
        if (e.key === "ArrowRight") {
            next = (i + 1) % tabs.length;
        } else if (e.key === "ArrowLeft") {
            next = (i - 1 + tabs.length) % tabs.length;
        } else if (e.key === "Home") {
            next = 0;
        } else if (e.key === "End") {
            next = tabs.length - 1;
        }
        if (next >= 0) {
            e.preventDefault();
            if (select(tabs[next].dataset.tab)) {
                tabs[next].focus();
            }
        }
    });

    function apply() {
        for (const t of tabs) {
            const on = t.dataset.tab === active;
            t.setAttribute("aria-selected", on ? "true" : "false");
            t.tabIndex = on ? 0 : -1;
            const panel = qs('[data-panel="' + t.dataset.tab + '"]', panelRoot);
            if (panel) {
                panel.hidden = !on;
            }
        }
    }

    function select(name, force) {
        if (name === active) {
            return true;
        }
        if (!force && opts.beforeChange && opts.beforeChange(active, name) === false) {
            return false;
        }
        active = name;
        apply();
        if (opts.onChange) {
            opts.onChange(name);
        }
        return true;
    }

    return {
        select: select,
        get active() {
            return active;
        },
    };
}

// ---------------------------------------------------------------------------
// The form
// ---------------------------------------------------------------------------

window.initGRPCForm = function(cfg) {
    cfg = cfg || {};
    const rootEl = qs("#grpcui");
    ROOT = rootEl;

    // The schema: services (full service name -> [{name, clientStream,
    // serverStream}]) and their definitions. Replaced when it's reloaded.
    let services = {};
    let serviceNames = [];
    let svcDescs = {};
    let mtdDescs = {};
    function applySchema(sc) {
        services = {};
        for (const svc of sc.services || []) {
            services[svc] = (sc.methods && sc.methods[svc]) || [];
        }
        serviceNames = Object.keys(services).sort();
        svcDescs = sc.svcDescs || {};
        mtdDescs = sc.mtdDescs || {};
    }
    applySchema(cfg);
    const invokeURI = cfg.invokeURI;
    const metadataURI = cfg.metadataURI;
    const debug = !!cfg.debug;
    const target = cfg.target || "";
    // what headers and the selected environment are kept under: the target,
    // unless its address can lead to different servers
    const serverID = cfg.serverID || target;
    const assistantURI = cfg.assistantURI || ""; // empty without -mcp
    const uploadURI = cfg.uploadURI || ""; // empty if flows can't upload
    const grpcurlOptions = cfg.grpcurlOptions || "";
    const defaultMetadata = (cfg.defaultMetadata || []).map(m => ({name: m.name, value: m.value, enabled: true}));

    const host = window.location.host;
    const KEYS = {
        history: `grpcui-history-${host}-${target}`,
        service: `grpcui-last-service-${host}-${target}`,
        method: `grpcui-last-method-${host}-${target}`,
        metadata: `grpcui-metadata-${host}-${target}`,
        tree: `grpcui-tree-${host}-${target}`,
        description: "grpcui-expand-description",
        metadataOpen: "grpcui-metadata-open",
        sidebar: "grpcui-sidebar-collapsed",
        theme: "grpcui-theme",
        env: `grpcui-active-env-${host}`,
    };

    const state = {
        service: null,
        method: null,
        schema: null,
        request: undefined,
        schemaReady: false,
        invoking: false,
        loadSeq: 0,
        activeExample: -1,
        activeSaved: null,
        // per-request metadata: rows, inherited names switched off for this
        // request, and whether inheritance is off entirely (history replay)
        requestRows: [],
        skipInherited: new Set(),
        inheritOff: false,
        // the form's default value for the selected method, to tell
        // whether the request was changed (see Drafts)
        defaultRequest: undefined,
    };

    // the running live call of a streaming method, if any (see Live calls)
    let live = null;

    const els = {
        tree: qs("#gu-tree"),
        search: qs("#gu-search"),
        breadcrumb: qs("#gu-breadcrumb"),
        methodCard: qs("#gu-method-card"),
        metadata: qs("#gu-metadata"),
        form: qs("#gu-form"),
        raw: qs("#gu-raw"),
        grpcurl: qs("#gu-grpcurl"),
        timeout: qs("#gu-timeout"),
        invoke: qs("#gu-invoke"),
        fake: qs("#gu-fake-btn"),
        reload: qs("#gu-reload-btn"),
        invokeLabel: qs("#gu-invoke-label"),
        response: qs("#gu-response"),
        respStatus: qs("#gu-resp-status"),
        respCopy: qs("#gu-resp-copy"),
        globalCount: qs("#gu-global-count"),
    };

    // replace <span data-icon="name"> placeholders from the template
    for (const ph of qsa("[data-icon]", rootEl)) {
        ph.replaceWith(icon(ph.dataset.icon, ph.dataset.size ? Number(ph.dataset.size) : 16, ph.className || ""));
    }
    for (const k of qsa("[data-kbd]", rootEl)) {
        k.textContent = k.dataset.kbd === "enter" ? (IS_MAC ? "⌘↵" : "Ctrl ↵") : (IS_MAC ? "⌘K" : "Ctrl K");
    }

    tooltip.init(rootEl);

    // ----- helpers about services and methods -----

    const hasService = svc => !!svc && Object.prototype.hasOwnProperty.call(services, svc);
    const methodInfo = (svc, m) => hasService(svc) ? services[svc].find(x => x.name === m) : undefined;
    const hasMethod = (svc, m) => !!methodInfo(svc, m);

    function streamKind(mi) {
        if (!mi) {
            return "";
        }
        if (mi.clientStream && mi.serverStream) {
            return "bidi";
        }
        return mi.clientStream ? "client" : mi.serverStream ? "server" : "";
    }

    function streamBadge(mi) {
        const kind = streamKind(mi);
        if (!kind) {
            return null;
        }
        const tips = {
            client: "Client streaming: you send several messages",
            server: "Server streaming: the server sends several messages",
            bidi: "Bidirectional streaming",
        };
        return h("span", {class: "badge badge-stream", "data-tooltip": tips[kind], text: kind});
    }

    function splitService(full) {
        const i = full.lastIndexOf(".");
        return i < 0 ? {pkg: "", name: full} : {pkg: full.slice(0, i), name: full.slice(i + 1)};
    }

    // "a.b.c" -> ["a", "a.b", "a.b.c"]
    function packagePrefixes(pkg) {
        if (!pkg) {
            return [];
        }
        const parts = pkg.split(".");
        return parts.map((_, i) => parts.slice(0, i + 1).join("."));
    }

    // ----- theme -----

    const themeBtn = qs("#gu-theme-btn");

    function themePref() {
        const v = storage.get(KEYS.theme);
        return v === "light" || v === "dark" ? v : "system";
    }

    function applyTheme(pref) {
        const de = document.documentElement;
        if (pref === "light" || pref === "dark") {
            de.setAttribute("data-theme", pref);
            storage.set(KEYS.theme, pref);
        } else {
            de.removeAttribute("data-theme");
            storage.set(KEYS.theme, "system");
        }
        const name = pref === "light" ? "sun" : pref === "dark" ? "moon" : "monitor";
        themeBtn.replaceChildren(icon(name));
        themeBtn.setAttribute("data-tooltip", "Theme: " + pref);
    }

    themeBtn.addEventListener("click", () => {
        const cur = themePref();
        openMenu(themeBtn, [
            {label: "Light", icon: "sun", checked: cur === "light", onSelect: () => applyTheme("light")},
            {label: "Dark", icon: "moon", checked: cur === "dark", onSelect: () => applyTheme("dark")},
            {label: "System", icon: "monitor", checked: cur === "system", onSelect: () => applyTheme("system")},
        ], {align: "end"});
    });
    applyTheme(themePref());

    // ----- sidebar: open/close -----

    const wideScreen = window.matchMedia("(min-width: 1024px)");

    function toggleSidebar(open) {
        if (wideScreen.matches) {
            const collapsed = open === undefined ? !rootEl.classList.contains("sidebar-collapsed") : !open;
            rootEl.classList.toggle("sidebar-collapsed", collapsed);
            storage.set(KEYS.sidebar, collapsed ? "true" : "false");
        } else {
            const isOpen = open === undefined ? !rootEl.classList.contains("sidebar-open") : open;
            rootEl.classList.toggle("sidebar-open", isOpen);
        }
    }

    if (storage.get(KEYS.sidebar) === "true") {
        rootEl.classList.add("sidebar-collapsed");
    }
    qs("#gu-sidebar-toggle").addEventListener("click", () => toggleSidebar());
    qs("#gu-scrim").addEventListener("click", () => toggleSidebar(false));
    wideScreen.addEventListener("change", () => rootEl.classList.remove("sidebar-open"));

    // ----- sidebar: package tree -----

    // Builds a tree of package segments. Each node: {name, full, children: Map, services: []}
    function buildPackageTree() {
        const root = {name: "", full: "", children: new Map(), services: []};
        for (const svc of serviceNames) {
            const {pkg, name} = splitService(svc);
            let node = root;
            if (pkg) {
                const parts = pkg.split(".");
                for (let i = 0; i < parts.length; i++) {
                    if (!node.children.has(parts[i])) {
                        node.children.set(parts[i], {name: parts[i], full: parts.slice(0, i + 1).join("."), children: new Map(), services: []});
                    }
                    node = node.children.get(parts[i]);
                }
            }
            node.services.push({full: svc, name: name});
        }
        return root;
    }

    let packageTree = buildPackageTree();
    const treeState = storage.getJSON(KEYS.tree, {}) || {};
    let treeFilter = "";

    function sortedChildren(node) {
        return Array.from(node.children.values()).sort((a, b) => a.name.localeCompare(b.name));
    }

    function isExpanded(key, fallback) {
        return Object.prototype.hasOwnProperty.call(treeState, key) ? !!treeState[key] : fallback;
    }

    function tagButton(scopeKeys, label) {
        const count = h("span", {class: "tag-count"});
        const btn = h("button", {
            type: "button",
            class: "btn btn-ghost btn-icon btn-xs tree-tag",
            "aria-label": "Metadata for " + label,
            "data-tooltip": "Metadata for " + label,
            tabindex: "-1",
        }, icon("tag", 13), count);
        btn.dataset.scopes = JSON.stringify(scopeKeys);
        btn.addEventListener("click", e => {
            e.stopPropagation();
            openScopeSheet(scopeKeys, scopeKeys[scopeKeys.length - 1]);
        });
        return btn;
    }

    function treeItem(kind, key, depth, rowChildren, groupItems, expanded) {
        const li = h("li", {class: "tree-item tree-" + kind, role: "treeitem", tabindex: "-1"});
        li.dataset.key = key;
        const row = h("div", {class: "tree-row", style: {"--depth": String(depth)}}, rowChildren);
        row.style.setProperty("--depth", String(depth));
        li.appendChild(row);
        if (groupItems) {
            li.setAttribute("aria-expanded", expanded ? "true" : "false");
            const ul = h("ul", {role: "group"}, groupItems);
            ul.hidden = !expanded;
            li.appendChild(ul);
        }
        return li;
    }

    function renderPackageNode(node, depth, q, parentFull) {
        // compact a chain of single-child levels into one row
        const levels = [node.full];
        let n = node;
        while (n.children.size === 1 && n.services.length === 0) {
            n = n.children.values().next().value;
            levels.push(n.full);
        }
        const label = parentFull ? n.full.slice(parentFull.length + 1) : n.full;
        const selfMatch = q && n.full.toLowerCase().includes(q);
        const childQ = selfMatch ? "" : q;
        const items = [];
        for (const c of sortedChildren(n)) {
            const li = renderPackageNode(c, depth + 1, childQ, n.full);
            if (li) {
                items.push(li);
            }
        }
        for (const s of n.services) {
            const li = renderServiceNode(s, depth + 1, childQ);
            if (li) {
                items.push(li);
            }
        }
        if (q && items.length === 0) {
            return null;
        }
        const key = "pkg:" + n.full;
        const holdsSelection = !!state.service && state.service.startsWith(n.full + ".");
        const expanded = q ? true : isExpanded(key, holdsSelection || serviceNames.length <= 12);
        const scopes = levels.map(l => "pkg:" + l);
        return treeItem("pkg", key, depth, [
            h("span", {class: "tree-twisty"}, icon("chevron-down", 14)),
            icon("package", 14, "tree-kind"),
            h("span", {class: "tree-label", title: n.full, text: label}),
            tagButton(scopes, "package " + n.full),
        ], items, expanded);
    }

    function renderServiceNode(svc, depth, q) {
        const methods = services[svc.full] || [];
        const svcMatch = q && svc.full.toLowerCase().includes(q);
        const shown = q && !svcMatch
            ? methods.filter(m => (svc.full + "." + m.name).toLowerCase().includes(q))
            : methods;
        if (q && shown.length === 0) {
            return null;
        }
        const key = "svc:" + svc.full;
        const expanded = q ? true : isExpanded(key, true);
        const items = shown.map(m => renderMethodNode(svc.full, m, depth + 1));
        const desc = svcDescs[svc.full] ? dedent(svcDescs[svc.full]) : "";
        const label = h("span", {class: "tree-label", text: svc.name});
        if (desc) {
            label.setAttribute("data-tooltip", desc);
            label.setAttribute("data-tooltip-mono", "");
        } else {
            label.title = svc.full;
        }
        return treeItem("svc", key, depth, [
            h("span", {class: "tree-twisty"}, icon("chevron-down", 14)),
            icon("server", 14, "tree-kind"),
            label,
            tagButton(["svc:" + svc.full], "service " + svc.full),
        ], items, expanded);
    }

    function renderMethodNode(svc, m, depth) {
        const li = treeItem("method", "mtd:" + svc + "." + m.name, depth, [
            h("span", {class: "tree-twisty"}),
            h("span", {class: "tree-label", text: m.name, title: svc + "/" + m.name}),
            streamBadge(m),
            tagButton(["mtd:" + svc + "." + m.name], "method " + m.name),
        ], null, false);
        li.dataset.service = svc;
        li.dataset.method = m.name;
        li.setAttribute("aria-selected", "false");
        return li;
    }

    function renderTree() {
        const q = treeFilter.trim().toLowerCase();
        const items = [];
        for (const c of sortedChildren(packageTree)) {
            const li = renderPackageNode(c, 0, q, "");
            if (li) {
                items.push(li);
            }
        }
        for (const s of packageTree.services) {
            const li = renderServiceNode(s, 0, q);
            if (li) {
                items.push(li);
            }
        }
        els.tree.replaceChildren();
        if (items.length === 0) {
            els.tree.appendChild(h("div", {class: "tree-empty"},
                serviceNames.length === 0 ? (serverState === "down" ? "Waiting for the server to come up…" : "This server has no services to show.") : "No methods match “" + treeFilter.trim() + "”."));
        } else {
            els.tree.appendChild(h("ul", {role: "group"}, items));
        }
        updateTreeSelection(false);
        updateScopeCounts();
    }

    function visibleTreeItems() {
        return qsa(".tree-item", els.tree).filter(li => !li.parentElement.closest("[hidden]"));
    }

    function setExpanded(li, expanded) {
        if (!li.hasAttribute("aria-expanded")) {
            return;
        }
        li.setAttribute("aria-expanded", expanded ? "true" : "false");
        const ul = li.querySelector(":scope > ul");
        if (ul) {
            ul.hidden = !expanded;
        }
        if (!treeFilter.trim()) {
            treeState[li.dataset.key] = expanded;
            storage.setJSON(KEYS.tree, treeState);
        }
    }

    function focusTreeItem(li) {
        if (!li) {
            return;
        }
        qsa('.tree-item[tabindex="0"]', els.tree).forEach(x => x.tabIndex = -1);
        li.tabIndex = 0;
        li.focus();
    }

    function activateTreeItem(li) {
        if (li.classList.contains("tree-method")) {
            selectMethod(li.dataset.service, li.dataset.method);
        } else {
            setExpanded(li, li.getAttribute("aria-expanded") !== "true");
        }
    }

    function updateTreeSelection(scroll) {
        let selected = null;
        for (const li of qsa(".tree-method", els.tree)) {
            const on = li.dataset.service === state.service && li.dataset.method === state.method;
            li.setAttribute("aria-selected", on ? "true" : "false");
            if (on) {
                selected = li;
            }
        }
        qsa('.tree-item[tabindex="0"]', els.tree).forEach(x => x.tabIndex = -1);
        const rovingTarget = selected || qs(".tree-item", els.tree);
        if (rovingTarget) {
            rovingTarget.tabIndex = 0;
        }
        if (selected) {
            // make sure every ancestor is expanded
            let p = selected.parentElement.closest(".tree-item");
            while (p) {
                if (p.getAttribute("aria-expanded") === "false") {
                    setExpanded(p, true);
                }
                p = p.parentElement.closest(".tree-item");
            }
            if (scroll) {
                selected.scrollIntoView({block: "nearest"});
            }
        }
    }

    els.tree.addEventListener("click", e => {
        const row = e.target.closest(".tree-row");
        if (!row) {
            return;
        }
        const li = row.parentElement;
        focusTreeItem(li);
        activateTreeItem(li);
    });

    els.tree.addEventListener("keydown", e => {
        // only handle keys when a tree item itself has focus (not a button in it)
        const cur = e.target.classList && e.target.classList.contains("tree-item") ? e.target : null;
        if (!cur || e.metaKey || e.ctrlKey || e.altKey) {
            return;
        }
        const items = visibleTreeItems();
        const i = items.indexOf(cur);
        const expandable = cur.hasAttribute("aria-expanded");
        const expanded = cur.getAttribute("aria-expanded") === "true";
        switch (e.key) {
            case "ArrowDown":
                focusTreeItem(items[Math.min(i + 1, items.length - 1)]);
                break;
            case "ArrowUp":
                if (i === 0) {
                    els.search.focus();
                } else {
                    focusTreeItem(items[i - 1]);
                }
                break;
            case "Home":
                focusTreeItem(items[0]);
                break;
            case "End":
                focusTreeItem(items[items.length - 1]);
                break;
            case "ArrowRight":
                if (expandable && !expanded) {
                    setExpanded(cur, true);
                } else if (expandable) {
                    focusTreeItem(items[i + 1]);
                }
                break;
            case "ArrowLeft":
                if (expandable && expanded) {
                    setExpanded(cur, false);
                } else {
                    focusTreeItem(cur.parentElement.closest(".tree-item"));
                }
                break;
            case "Enter":
            case " ":
                activateTreeItem(cur);
                break;
            default:
                return;
        }
        e.preventDefault();
    });

    els.search.addEventListener("input", () => {
        treeFilter = els.search.value;
        renderTree();
    });
    els.search.addEventListener("keydown", e => {
        if (e.key === "ArrowDown") {
            e.preventDefault();
            focusTreeItem(visibleTreeItems()[0]);
        } else if (e.key === "Enter") {
            e.preventDefault();
            const first = qs(".tree-method", els.tree);
            if (first) {
                selectMethod(first.dataset.service, first.dataset.method);
                focusTreeItem(first);
            }
        } else if (e.key === "Escape" && els.search.value) {
            e.preventDefault();
            e.stopPropagation();
            els.search.value = "";
            treeFilter = "";
            renderTree();
        }
    });

    function focusSearch() {
        if (!wideScreen.matches) {
            toggleSidebar(true);
        } else if (rootEl.classList.contains("sidebar-collapsed")) {
            toggleSidebar(true);
        }
        els.search.focus();
        els.search.select();
    }

    // ----- breadcrumb and method card -----

    function renderBreadcrumb() {
        const bc = els.breadcrumb;
        bc.replaceChildren();
        if (!state.service) {
            return;
        }
        const {pkg, name} = splitService(state.service);
        if (pkg) {
            bc.appendChild(h("span", {class: "crumb crumb-pkg", text: pkg}));
            bc.appendChild(icon("chevron-right", 14, "crumb-pkg"));
        }
        bc.appendChild(h("span", {class: "crumb", text: name}));
        bc.appendChild(icon("chevron-right", 14));
        bc.appendChild(h("span", {class: "crumb crumb-current", text: state.method}));
    }

    function renderMethodCard() {
        if (!state.service) {
            els.methodCard.replaceChildren();
            return;
        }
        const full = state.service + "." + state.method;
        const def = dedent(mtdDescs[full] || "");
        const details = h("details", {class: "card gu-method-card"},
            h("summary", {class: "card-head"},
                h("div", {class: "gu-method-titles"},
                    h("div", {class: "gu-method-name"}, h("span", {text: state.method}), streamBadge(methodInfo(state.service, state.method))),
                    h("div", {class: "gu-method-svc mono", text: state.service})),
                draftBadge(),
                def ? h("span", {class: "gu-method-toggle muted"}, "Definition", icon("chevron-down", 14, "chevron")) : null),
            def ? h("pre", {class: "gu-method-def", text: def}) : null);
        details.open = !!def && storage.get(KEYS.description) !== "false";
        details.addEventListener("toggle", () => storage.set(KEYS.description, details.open ? "true" : "false"));
        if (!def) {
            details.querySelector("summary").addEventListener("click", e => e.preventDefault());
        }
        els.methodCard.replaceChildren(details);
    }

    // ----- method selection -----

    function setInvokeEnabled(on) {
        els.invoke.disabled = !on;
        els.fake.disabled = !on;
        if (typeof updateInvokeButton === "function" && live) {
            updateInvokeButton();
        }
    }

    function persistSelection() {
        if (!hasMethod(state.service, state.method)) {
            return;
        }
        storage.set(KEYS.service, state.service);
        storage.set(KEYS.method, state.method);
        try {
            const url = new URL(window.location.href);
            url.searchParams.set("serviceName", state.service);
            url.searchParams.set("methodName", state.method);
            window.history.replaceState(null, "", url.toString());
        } catch (e) {
            // ignore: some embedding pages do not allow replaceState
        }
    }

    // Selects a method and loads its schema. opts.onReady runs once the form
    // has been built.
    function selectMethod(svc, method, opts) {
        opts = opts || {};
        if (!hasMethod(svc, method)) {
            return;
        }
        if (validation && !validation.element.isConnected) {
            validation = null;
        }
        // keep what was typed for the method we are leaving
        flushDraft();
        state.schemaReady = false;
        const changed = svc !== state.service || method !== state.method;
        if (changed && state.service) {
            saveResponseView(state.service, state.method);
        }
        state.service = svc;
        state.method = method;
        if (changed) {
            state.activeExample = -1;
            state.activeSaved = null;
            if (!opts.fromLoad) {
                // a history replay only switches inheritance off for that
                // request; the method's draft, if any, is restored below
                state.inheritOff = false;
                state.skipInherited = new Set();
                state.requestRows = [];
            }
        }
        if (!wideScreen.matches) {
            toggleSidebar(false);
        }
        updateTreeSelection(true);
        renderBreadcrumb();
        renderMethodCard();
        renderMetadataSection();
        if (changed) {
            stopLiveCall();
        }
        if (!changed || opts.fromLoad || !restoreResponseView(svc, method)) {
            resetResponse();
        }
        updateSavedButton();

        state.schemaReady = false;
        state.schema = null;
        setInvokeEnabled(false);
        els.form.replaceChildren(h("div", {class: "form-skeleton", "aria-busy": "true"}, h("div"), h("div"), h("div")));
        updateFormTools();

        const seq = ++state.loadSeq;
        Promise.all([api(metadataURI + "?method=" + encodeURIComponent(svc + "." + method)), draftsReady, settingsReady])
            .then(([schema]) => {
                if (seq !== state.loadSeq) {
                    return;
                }
                buildRequestForm(schema);
                if (!opts.fromLoad) {
                    restoreDraft();
                }
                persistSelection();
                if (opts.onReady) {
                    opts.onReady();
                }
            })
            .catch(e => {
                if (seq !== state.loadSeq) {
                    return;
                }
                if (debug) {
                    console.trace(e);
                }
                els.form.replaceChildren(alertBox("destructive", "Couldn't load this method", e.message));
                updateFormTools();
            });
    }

    function alertBox(variant, title, desc) {
        return h("div", {class: "alert alert-" + variant, role: variant === "destructive" ? "alert" : null},
            icon(variant === "destructive" ? "alert" : "info", 16),
            h("div", {class: "alert-body"},
                h("div", {class: "alert-title", text: title}),
                desc ? h("div", {class: "alert-desc", text: desc}) : null));
    }

    // Fetches JSON. Adds headers from the optional window.grpcui.requestHeaders()
    // hook (the standalone page uses it for the CSRF token).
    function requestHeaders(url, method, hasBody) {
        const headers = {};
        if (hasBody) {
            headers["Content-Type"] = "application/json";
        }
        const hook = window.grpcui && window.grpcui.requestHeaders;
        if (typeof hook === "function") {
            Object.assign(headers, hook({url: url, method: method}) || {});
        }
        return headers;
    }

    async function api(url, opts) {
        opts = opts || {};
        const headers = requestHeaders(url, opts.method || "GET", opts.body !== undefined);
        let resp;
        try {
            resp = await fetch(url, {
                method: opts.method || "GET",
                headers: headers,
                body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
                credentials: "same-origin",
                keepalive: !!opts.keepalive,
            });
        } catch (e) {
            const err = new Error("Couldn't reach the gRPC UI server. Check that it's still running.");
            err.status = 0;
            throw err;
        }
        const text = await resp.text();
        if (!resp.ok) {
            const err = new Error((text || "").trim() || resp.statusText || ("HTTP " + resp.status));
            err.status = resp.status;
            throw err;
        }
        return text ? JSON.parse(text) : null;
    }

    // ---------------------------------------------------------------------
    // Metadata scopes
    //
    // Metadata can be set at several scopes. For a selected method the chain
    // is, lowest priority first:
    //   server defaults (-default-header flags, read-only), global, each package prefix
    //   (a, a.b, a.b.c), the service, the method, then this request.
    // A header set at a higher scope replaces every value of that header
    // from lower scopes. A row that is switched off removes the header from
    // that scope down. Names compare case-insensitively.
    // ---------------------------------------------------------------------

    // Scopes and the selected environment are "settings". They are kept in
    // grpcui's database when it has one (see "Loading and saving settings").
    let settingsRemote = !!cfg.storageURI;
    let settingsState = "loading"; // or "ready" or "error"
    let settingsReady = null; // resolves (never rejects) when loading ends

    function localScopes() {
        const v = storage.getJSON(KEYS.metadata, {});
        return v && typeof v === "object" && !Array.isArray(v) ? v : {};
    }

    let mdScopes = settingsRemote ? {} : localScopes();

    function scopeRows(key) {
        if (!Array.isArray(mdScopes[key])) {
            mdScopes[key] = [];
        }
        return mdScopes[key];
    }

    function rowsFor(key) {
        if (key === "defaults") {
            return defaultMetadata;
        }
        return Array.isArray(mdScopes[key]) ? mdScopes[key] : [];
    }

    // Saves the rows of a scope after they changed: soon, or at once if now
    // is set. Resolves to the error if that failed.
    function saveScope(key, now) {
        if (settingsState !== "ready") {
            // saving replaces the whole scope, so what is stored must be known
            const e = new Error("Your headers aren't loaded.");
            toast("Couldn't save headers", {variant: "error", description: e.message});
            return Promise.resolve(e);
        }
        if (settingsRemote) {
            return saveRemoteScope(key, now);
        }
        // keep arrays in memory (editors hold references), but skip empty
        // ones when saving
        const out = {};
        for (const k of Object.keys(mdScopes)) {
            if (Array.isArray(mdScopes[k]) && mdScopes[k].length) {
                out[k] = mdScopes[k];
            }
        }
        storage.setJSON(KEYS.metadata, out);
        return Promise.resolve(null);
    }

    function scopeCount(key) {
        return rowsFor(key).filter(r => r.name && r.name.trim()).length;
    }

    function scopeName(key) {
        if (key === "defaults") {
            return "server defaults";
        }
        if (key === "global") {
            return "global";
        }
        if (key === "request") {
            return "this request";
        }
        if (key === "environment") {
            return "the assistant's environment";
        }
        if (key === "flow") {
            return "the flow";
        }
        return key.slice(key.indexOf(":") + 1);
    }

    function scopeTitle(key) {
        if (key === "global") {
            return "Global";
        }
        const kind = key.startsWith("pkg:") ? "Package" : key.startsWith("svc:") ? "Service" : "Method";
        return kind + " " + scopeName(key);
    }

    function scopeHelp(key) {
        const name = scopeName(key);
        if (key === "global") {
            return "Sent with every request. Packages, services and methods can override these.";
        }
        if (key.startsWith("pkg:")) {
            return "Sent with every method in " + name + " and the packages under it. Deeper packages, services and methods override these.";
        }
        if (key.startsWith("svc:")) {
            return "Sent with every method of " + name + ". Methods override these.";
        }
        return "Sent with every call to " + name + ".";
    }

    // The scopes a given scope inherits from, lowest priority first.
    function chainAbove(key) {
        if (key === "global") {
            return ["defaults"];
        }
        if (key.startsWith("pkg:")) {
            const prefixes = packagePrefixes(key.slice(4));
            return ["defaults", "global"].concat(prefixes.slice(0, -1).map(p => "pkg:" + p));
        }
        if (key.startsWith("svc:")) {
            const svc = key.slice(4);
            return ["defaults", "global"].concat(packagePrefixes(splitService(svc).pkg).map(p => "pkg:" + p));
        }
        if (key.startsWith("mtd:")) {
            const full = key.slice(4);
            const svc = full.slice(0, full.lastIndexOf("."));
            return chainAbove("svc:" + svc).concat(["svc:" + svc]);
        }
        return [];
    }

    function chainFor(svc, method) {
        return chainAbove("mtd:" + svc + "." + method).concat(["mtd:" + svc + "." + method]);
    }

    // Merges layers into a Map: lower-case name -> {name, values, source}.
    // layers: array of scope keys or {key, rows} objects.
    function resolveMetadata(layers) {
        const eff = new Map();
        for (const layer of layers) {
            const key = typeof layer === "string" ? layer : layer.key;
            const rows = typeof layer === "string" ? rowsFor(layer) : layer.rows;
            const byName = new Map();
            for (const r of rows) {
                const name = (r.name || "").trim();
                if (!name) {
                    continue;
                }
                const lk = name.toLowerCase();
                if (!byName.has(lk)) {
                    byName.set(lk, {name: name, values: [], on: false});
                }
                const g = byName.get(lk);
                if (r.enabled !== false) {
                    g.values.push(r.value || "");
                    g.on = true;
                }
            }
            for (const [lk, g] of byName) {
                if (g.on) {
                    eff.set(lk, {name: g.name, values: g.values, source: key});
                } else {
                    eff.delete(lk);
                }
            }
        }
        return eff;
    }

    function flattenMetadata(eff) {
        const out = [];
        for (const e of eff.values()) {
            for (const v of e.values) {
                out.push({name: e.name, value: v, source: e.source});
            }
        }
        return out;
    }

    function inheritedMetadata() {
        if (!state.service) {
            return new Map();
        }
        return resolveMetadata(chainFor(state.service, state.method));
    }

    // The request's own enabled header rows, without any that only came from
    // inherited scopes (rows filled in by a history replay are marked fromScope).
    function ownRequestHeaders() {
        return state.requestRows
            .filter(r => r.enabled !== false && !r.fromScope && r.name && r.name.trim())
            .map(r => ({name: r.name.trim(), value: r.value || ""}));
    }

    // The metadata that is actually sent for the current request.
    function effectiveMetadata() {
        const request = {key: "request", rows: state.requestRows};
        if (state.inheritOff || !state.service) {
            return flattenMetadata(resolveMetadata([request]));
        }
        const skip = {key: "skip", rows: Array.from(state.skipInherited).map(n => ({name: n, enabled: false}))};
        return flattenMetadata(resolveMetadata(chainFor(state.service, state.method).concat([skip, request])));
    }

    // Editable list of {name, value, enabled} rows. Mutates rows in place and
    // calls onChange after every edit.
    function metadataEditor(rows, onChange) {
        const list = h("div", {class: "md-rows"});

        function rowEl(r) {
            const sw = h("input", {type: "checkbox", class: "switch", checked: r.enabled !== false, "aria-label": "Send this header", "data-tooltip": "Send this header"});
            const name = h("input", {class: "input input-sm mono md-name", placeholder: "name", value: r.name || "", spellcheck: "false", autocomplete: "off", "aria-label": "Header name"});
            const value = h("input", {class: "input input-sm mono md-value", placeholder: "value", value: r.value || "", spellcheck: "false", autocomplete: "off", "aria-label": "Header value"});
            const del = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Remove header", "data-tooltip": "Remove"}, icon("x", 14));
            const el = h("div", {class: "md-row" + (r.enabled === false ? " off" : "")}, sw, name, value, del);
            sw.addEventListener("change", () => {
                r.enabled = sw.checked;
                el.classList.toggle("off", !sw.checked);
                onChange();
            });
            name.addEventListener("input", () => {
                r.name = name.value;
                delete r.fromScope;
                onChange();
            });
            value.addEventListener("input", () => {
                r.value = value.value;
                delete r.fromScope;
                onChange();
            });
            del.addEventListener("click", () => {
                const i = rows.indexOf(r);
                if (i >= 0) {
                    rows.splice(i, 1);
                }
                const next = el.nextElementSibling || el.previousElementSibling;
                el.remove();
                onChange();
                const focusTarget = next ? qs(".md-name", next) : addBtn;
                focusTarget.focus();
            });
            return el;
        }

        const addBtn = h("button", {type: "button", class: "btn btn-ghost btn-xs md-add"}, icon("plus", 14), "Add header");
        addBtn.addEventListener("click", () => {
            const r = {name: "", value: "", enabled: true};
            rows.push(r);
            const el = rowEl(r);
            list.appendChild(el);
            qs(".md-name", el).focus();
            onChange();
        });
        rows.forEach(r => list.appendChild(rowEl(r)));
        return h("div", {class: "md-editor"}, list, addBtn);
    }

    // Read-only list of inherited headers.
    // opts: {isOn(lk), setOn(lk, on), isOverridden(lk), onOverride(entry), onOpenSource(key)}
    function inheritedList(eff, opts) {
        const wrap = h("div", {class: "md-inh"});
        for (const [lk, e] of eff) {
            const on = opts.isOn ? opts.isOn(lk) : true;
            const overridden = opts.isOverridden ? opts.isOverridden(lk) : false;
            let toggle = h("span");
            if (opts.setOn) {
                toggle = h("input", {type: "checkbox", class: "switch", checked: on, "aria-label": "Send " + e.name + " with this request", "data-tooltip": "Send with this request"});
                toggle.addEventListener("change", () => opts.setOn(lk, toggle.checked));
            }
            const sourceLabel = "from " + scopeName(e.source);
            const source = e.source === "defaults"
                ? h("span", {class: "badge md-source", text: sourceLabel, "data-tooltip": "Set with the -default-header flag when grpcui started"})
                : h("button", {type: "button", class: "badge md-source", text: sourceLabel, "data-tooltip": "Edit " + scopeTitle(e.source).toLowerCase()});
            if (e.source !== "defaults") {
                source.addEventListener("click", () => opts.onOpenSource(e.source));
            }
            const meta = h("div", {class: "md-inh-meta"}, overridden ? h("span", {class: "badge badge-outline", text: "overridden"}) : null, source);
            if (opts.onOverride) {
                const ov = h("button", {type: "button", class: "btn btn-ghost btn-xs", "data-tooltip": "Copy to this scope to change it"}, "Override");
                ov.addEventListener("click", () => opts.onOverride(e));
                meta.appendChild(ov);
            }
            wrap.appendChild(h("div", {class: "md-inh-row" + (on ? "" : " off") + (overridden ? " overridden" : "")},
                toggle,
                h("span", {class: "md-name", text: e.name, title: e.name}),
                h("span", {class: "md-value", text: e.values.join(", "), title: e.values.join("\n")}),
                meta));
        }
        return wrap;
    }

    // ----- Metadata card in the request panel -----

    let mdCountEl = null;
    let mdInheritedEl = null;

    function renderMetadataSection() {
        mdCountEl = h("span", {class: "badge badge-secondary"});
        mdInheritedEl = h("div", {class: "md-inherited"});
        const editor = metadataEditor(state.requestRows, () => refreshMetadataViews());
        const details = h("details", {class: "card gu-md-card"},
            h("summary", {class: "card-head"},
                icon("chevron-down", 16, "chevron"),
                h("span", {text: "Metadata"}),
                mdCountEl),
            h("div", {class: "card-body"},
                mdInheritedEl,
                h("div", {class: "md-section"},
                    h("h3", {class: "md-title", text: "This request"}),
                    editor)));
        details.open = storage.get(KEYS.metadataOpen) !== "false";
        details.addEventListener("toggle", () => storage.set(KEYS.metadataOpen, details.open ? "true" : "false"));
        els.metadata.replaceChildren(details);
        refreshMetadataViews();
    }

    function refreshMetadataViews() {
        if (!mdCountEl) {
            return;
        }
        const n = effectiveMetadata().length;
        mdCountEl.textContent = String(n);
        mdCountEl.hidden = n === 0;

        const content = [];
        if (state.inheritOff) {
            const on = h("button", {type: "button", class: "btn btn-outline btn-xs"}, "Turn on");
            on.addEventListener("click", () => {
                state.inheritOff = false;
                refreshMetadataViews();
            });
            content.push(h("div", {class: "notice"}, icon("info", 14),
                h("span", null, "Inherited metadata is off, so this request replays exactly as it was sent."),
                h("div", {class: "gu-spacer"}), on));
        } else if (state.service) {
            const eff = inheritedMetadata();
            const requestNames = new Set(state.requestRows.filter(r => r.name && r.name.trim()).map(r => r.name.trim().toLowerCase()));
            if (eff.size > 0) {
                content.push(h("h3", {class: "md-title", text: "Inherited"}));
                content.push(inheritedList(eff, {
                    isOn: lk => !state.skipInherited.has(lk),
                    setOn: (lk, on) => {
                        if (on) {
                            state.skipInherited.delete(lk);
                        } else {
                            state.skipInherited.add(lk);
                        }
                        refreshMetadataViews();
                    },
                    isOverridden: lk => requestNames.has(lk),
                    onOpenSource: key => openScopeSheet([key], key),
                }));
            } else {
                content.push(h("p", {class: "md-empty"},
                    "Nothing inherited. Use the ", icon("tag", 12), " button next to a package, service or method to set metadata for all of its calls."));
            }
        }
        mdInheritedEl.replaceChildren(h("div", {class: "md-section"}, content));
        updateCurlCommand();
        scheduleDraftSave();
    }

    // ----- scope panel -----

    function updateScopeCounts() {
        for (const btn of qsa(".tree-tag", els.tree)) {
            let keys = [];
            try {
                keys = JSON.parse(btn.dataset.scopes || "[]");
            } catch (e) {
                keys = [];
            }
            const n = keys.reduce((sum, k) => sum + scopeCount(k), 0);
            btn.classList.toggle("has-count", n > 0);
            qs(".tag-count", btn).textContent = n > 0 ? String(n) : "";
        }
        const g = scopeCount("global");
        els.globalCount.textContent = String(g);
        els.globalCount.hidden = g === 0;
    }

    // Opens the metadata panel for one of the given scopes. keys has more
    // than one entry for a compacted package row (a level picker is shown).
    let openScopeSheets = 0;
    function openScopeSheet(keys, initial) {
        let current = initial || keys[keys.length - 1];
        const body = h("div");
        openScopeSheets++;
        const sheet = openSheet({
            title: "Metadata",
            body: body,
            footer: [h("span", {class: "muted text-sm", text: settingsRemote ? "Saved in grpcui's database." : "Saved in this browser."})],
            onClose: () => {
                openScopeSheets--;
                settingsEditorClosed();
            },
        });

        function onEdit() {
            saveScope(current);
            updateScopeCounts();
            refreshMetadataViews();
        }

        function render() {
            sheet.setTitle("Metadata · " + scopeTitle(current));
            sheet.setDescription(scopeHelp(current));
            if (settingsState === "loading") {
                body.replaceChildren(h("p", {class: "muted text-sm", "aria-busy": "true", text: "Loading your headers…"}));
                settingsReady.then(render);
                return;
            }
            if (settingsState === "error") {
                const retry = h("button", {type: "button", class: "btn btn-outline btn-sm"}, icon("refresh", 14), "Retry");
                retry.addEventListener("click", () => {
                    loadSettings();
                    render();
                });
                body.replaceChildren(alertBox("destructive", "Couldn't load your headers", settingsError), retry);
                return;
            }
            const parts = [];
            if (keys.length > 1) {
                const seg = h("div", {class: "segmented", role: "group", "aria-label": "Package level", style: {marginBottom: "16px", flexWrap: "wrap"}});
                for (const k of keys) {
                    const b = h("button", {type: "button", "aria-pressed": k === current ? "true" : "false", class: "mono", text: scopeName(k)});
                    b.addEventListener("click", () => {
                        current = k;
                        render();
                    });
                    seg.appendChild(b);
                }
                parts.push(seg);
            }
            parts.push(h("div", {class: "md-section"},
                h("h3", {class: "md-title", text: "Set here"}),
                metadataEditor(scopeRows(current), onEdit)));
            const eff = resolveMetadata(chainAbove(current));
            if (eff.size > 0) {
                const own = new Set(rowsFor(current).filter(r => r.name && r.name.trim()).map(r => r.name.trim().toLowerCase()));
                parts.push(h("div", {class: "md-section"},
                    h("h3", {class: "md-title", text: "Inherited"}),
                    inheritedList(eff, {
                        isOverridden: lk => own.has(lk),
                        onOverride: e => {
                            scopeRows(current).push({name: e.name, value: e.values[0] || "", enabled: true});
                            onEdit();
                            render();
                        },
                        onOpenSource: key => {
                            if (keys.includes(key)) {
                                current = key;
                                render();
                            } else {
                                openScopeSheet([key], key);
                            }
                        },
                    })));
            }
            parts.push(h("p", {class: "muted text-sm", style: {marginTop: "16px"}},
                "Switch a header off here to stop it being inherited from above."));
            body.replaceChildren(...parts);
        }
        render();
    }

    qs("#gu-global-md").addEventListener("click", () => openScopeSheet(["global"], "global"));

    // Makes global metadata send header name with the value prefix +
    // {{varName}} (such as "authorization: Bearer {{accessToken}}"), so
    // every later call carries a value a flow saved. Throws if it can't.
    async function useVarAsHeader(name, prefix, varName) {
        await settingsReady;
        if (settingsState !== "ready") {
            throw new Error("Your headers aren't loaded.");
        }
        const want = (prefix || "") + "{{" + varName + "}}";
        const rows = scopeRows("global");
        const r = rows.find(x => (x.name || "").trim().toLowerCase() === name.trim().toLowerCase());
        if (r) {
            if (r.value === want && r.enabled !== false) {
                return;
            }
            r.value = want;
            r.enabled = true;
        } else {
            rows.push({name: name.trim(), value: want, enabled: true});
        }
        updateScopeCounts();
        refreshMetadataViews();
        const e = await saveScope("global", true);
        if (e) {
            throw e;
        }
    }

    // ---------------------------------------------------------------------
    // Request form
    //
    // There are three representations of the request to keep in sync: the
    // raw JSON (JSON tab), the request object (state.request) and the form,
    // which is a hierarchy of inputs.
    //
    // If the raw JSON is edited, it is parsed and the whole form is rebuilt
    // from the result. As form inputs are edited, their paths are used to
    // update the request object in place, and the JSON is re-serialized.
    //
    // Each input has: parent, children (array or object), value, setValue(v),
    // and onChange/onAdd/onDelete(child, revPath, val) which bubble changes
    // up the tree. revPath is reversed: first element is the leaf.
    //
    // The add*ToForm functions take (schema, container, parent, pathLen,
    // value, allowMissing, fld). They render into container and return the
    // new input; the caller attaches it to the parent. If allowMissing is
    // true, missing required fields get defaults; otherwise they throw.
    // ---------------------------------------------------------------------

    let radioSeq = 0;

    function buildRequestForm(schema) {
        state.schema = schema;
        let requestObj = defaultMessageValue(schema, schema.requestType);
        if (schema.requestStream) {
            requestObj = [requestObj];
        }
        state.defaultRequest = JSON.parse(JSON.stringify(requestObj === undefined ? null : requestObj));
        try {
            rebuildRequestForm(requestObj, true);
        } catch (e) {
            if (debug) {
                console.trace(e);
            }
            els.form.replaceChildren(alertBox("destructive", "Couldn't build the form", e.message || String(e)));
            updateFormTools();
            state.schemaReady = true;
            setInvokeEnabled(true);
            return;
        }
        updateJSONRequest(requestObj);
        state.schemaReady = true;
        setInvokeEnabled(true);
        updateMessageList(schema.messageTypes);
    }

    function updateMessageList(messageTypes) {
        const names = new Set([
            "google.protobuf.Int32Value", "google.protobuf.UInt32Value",
            "google.protobuf.Int64Value", "google.protobuf.UInt64Value",
            "google.protobuf.DoubleValue", "google.protobuf.FloatValue",
            "google.protobuf.StringValue", "google.protobuf.BytesValue",
            "google.protobuf.BoolValue", "google.protobuf.Timestamp",
            "google.protobuf.Duration", "google.protobuf.Value",
            "google.protobuf.Struct", "google.protobuf.ListValue",
        ]);
        for (const p of Object.keys(messageTypes || {})) {
            // Any can't hold itself, so leave it out
            if (p !== "google.protobuf.Any") {
                names.add(p);
            }
        }
        const list = qs("#grpc-message-types");
        if (list) {
            list.replaceChildren(...Array.from(names).sort().map(n => h("option", {value: n, text: n})));
        }
    }

    // Rebuilds the form so it represents newRequest. Throws if the value is
    // invalid; the existing form is kept in that case.
    function rebuildRequestForm(newRequest, allowMissing) {
        const schema = state.schema;
        const fldDef = {
            name: "",
            type: schema.requestType,
            oneOfFields: [],
            isMessage: true,
            isEnum: false,
            isArray: schema.requestStream,
            isMap: false,
            isRequired: false,
            defaultVal: null,
            description: "",
        };
        const table = h("table", {class: "form-table"},
            h("tr", {class: "form-root-head"},
                h("th", {colspan: "3"},
                    schema.requestStream ? h("span", {class: "badge badge-stream", text: "stream"}) : null,
                    h("span", {class: "mono", text: schema.requestType}))));
        const div = h("div", {class: "form-root"}, table);
        addElementToForm(schema, table, newRootInput(), 0, newRequest, allowMissing, fldDef);
        if (validation && !validation.element.isConnected) {
            validation = null;
        }
        if (validation && els.form.contains(validation.element)) {
            validation = null;
        }
        state.request = newRequest;
        refreshCollapsed(div);
        els.form.replaceChildren(div);
        updateFormTools();
    }

    // Adds an input for the field described by fld. Handles everything but
    // oneofs (those are only valid in a message; see addMessageToForm).
    function addElementToForm(schema, container, parent, pathLen, value, allowMissing, fld) {
        if (fld.isMap) {
            return addMapToForm(schema, container, parent, pathLen, value, allowMissing, fld);
        }
        if (fld.isArray) {
            return addArrayToForm(schema, container, parent, pathLen, value, allowMissing, "repeated " + fld.type, fld);
        }
        if (fld.type === "google.protobuf.ListValue") {
            // treat ListValue as if it were 'repeated Value'
            const elemType = {
                name: fld.name,
                protoName: fld.protoName,
                type: "google.protobuf.Value",
                oneOfFields: [],
                isMessage: true,
                isEnum: false,
                isArray: true,
                isMap: false,
                isRequired: false,
                defaultVal: null,
                description: fld.description,
            };
            return addArrayToForm(schema, container, parent, pathLen, value, allowMissing, fld.type, elemType);
        }
        if (fld.isMessage && !isWellKnown(fld.type)) {
            return addMessageToForm(schema, container, parent, pathLen, value, allowMissing, fld);
        }
        if (fld.type === "google.protobuf.Any") {
            return addAnyToForm(schema, container, parent, pathLen, value, allowMissing, fld);
        }

        // Remaining cases are leaf inputs. The root table needs a row and cell.
        container = maybeMakeInputContainer(container, pathLen);

        if (fld.isEnum) {
            return addEnumToForm(schema, container, parent, value, fld);
        }
        switch (fld.type) {
            case "int32": case "sint32": case "sfixed32": case "google.protobuf.Int32Value":
                return addIntToForm(container, parent, value, fld, MIN_INT32, MAX_INT32);
            case "uint32": case "fixed32": case "google.protobuf.UInt32Value":
                return addIntToForm(container, parent, value, fld, 0, MAX_UINT32);
            case "int64": case "sint64": case "sfixed64": case "google.protobuf.Int64Value":
                return addStringIntToForm(container, parent, value, fld, MIN_INT64, MAX_INT64);
            case "uint64": case "fixed64": case "google.protobuf.UInt64Value":
                return addStringIntToForm(container, parent, value, fld, "0", MAX_UINT64);
            case "double": case "float": case "google.protobuf.DoubleValue": case "google.protobuf.FloatValue":
                return addDoubleToForm(container, parent, value, fld);
            case "string": case "google.protobuf.StringValue":
                return addStringToForm(container, parent, value, fld);
            case "bytes": case "google.protobuf.BytesValue":
                return addBytesToForm(container, parent, value, fld);
            case "bool": case "google.protobuf.BoolValue":
                return addBoolToForm(container, parent, value, fld);
            case "google.protobuf.Timestamp":
                return addTimestampToForm(container, parent, value, fld);
            case "google.protobuf.Duration":
                return addDurationToForm(container, parent, value, fld);
            case "google.protobuf.Value": case "google.protobuf.Struct":
                return addJSONToForm(container, parent, value, fld, fld.type === "google.protobuf.Struct");
            default:
                throw new Error("Unable to handle non-message non-enum type " + fld.type);
        }
    }

    // Maps are rendered as arrays of key+value entries (that is also how the
    // schema describes them). The map input uses an array input for its
    // children and translates the array's change notifications into map keys.
    function addMapToForm(schema, container, parent, pathLen, value, allowMissing, fld) {
        const mapEntryFields = schema.messageTypes[fld.type];
        const mapType = "map<" + mapEntryFields[0].type + "," + mapEntryFields[1].type + ">";

        if (isUnset(value)) {
            value = {};
        } else if (typeof value !== "object" || Array.isArray(value)) {
            throw typeError(mapType, value, "object");
        }

        const input = new Input(parent);
        input.childKeys = [];

        const arrayVal = [];
        // JSON object keys are always strings; give 32-bit int and bool keys
        // their real type (64-bit ints stay strings, as in proto JSON)
        const keyType = mapEntryFields[0].type;
        const typedKey = function(k) {
            switch (keyType) {
                case "int32": case "sint32": case "sfixed32": case "uint32": case "fixed32":
                    return isStringInt(k) ? Number(k) : k;
                case "bool":
                    return k === "true" ? true : k === "false" ? false : k;
                default:
                    return k;
            }
        };
        for (const k of Object.keys(value)) {
            const entry = {};
            entry[mapEntryFields[0].name] = typedKey(k);
            entry[mapEntryFields[1].name] = value[k];
            arrayVal.push(entry);
            input.childKeys.push(k);
        }

        input.asArray = addArrayToForm(schema, container, input, pathLen, arrayVal, allowMissing, mapType, fld);

        input.doOnChange = function(child, revPath, val, nextFunc) {
            const index = +revPath[revPath.length - 1];
            const key = this.childKeys[index];
            if (revPath.length === 2 && revPath[0] === "key") {
                // the key changed: make sure keys stay unique
                const newKey = val;
                for (let i = 0; i < this.childKeys.length; i++) {
                    if (i !== index && !isUnset(this.childKeys[i]) && String(this.childKeys[i]) === String(newKey)) {
                        throw new Error('key "' + newKey + '" is a duplicate');
                    }
                }
                const entryVal = this.asArray.children[index]["value"].value;
                this.parent.onAdd(this, [newKey], entryVal);
                if (!isUnset(key)) {
                    this.parent.onDelete(this, [key]);
                }
                this.childKeys[index] = newKey;
                const entryRow = this.asArray.children[index] && this.asArray.children[index].row;
                if (entryRow && entryRow._container) {
                    movePaths(entryRow, mapEntryPath(pathOf(entryRow._container), newKey));
                }
                return;
            }
            if (isUnset(key)) {
                // not in the request object yet
                return;
            }
            // replace the last two path elements (index and 'value') with the key
            revPath.splice(revPath.length - 1, 1);
            revPath[revPath.length - 1] = key;
            this.parent[nextFunc].call(this.parent, this, revPath, val);
        };
        input.onAdd = function(child, revPath, val) {
            if (revPath.length <= 1) {
                // A new entry. An undefined key means it is not in the request
                // object yet, so the user can edit the key first.
                this.childKeys.push(undefined);
            } else {
                this.doOnChange(child, revPath, val, "onAdd");
            }
        };
        input.onChange = function(child, revPath, val) {
            this.doOnChange(child, revPath, val, "onChange");
        };
        input.onDelete = function(child, revPath) {
            const index = revPath[revPath.length - 1];
            const key = this.childKeys[index];
            if (isUnset(key)) {
                return;
            }
            if (revPath.length === 1) {
                this.parent.onDelete(this, [key]);
                this.childKeys.splice(index, 1);
                return;
            }
            revPath.splice(revPath.length - 1, 1);
            revPath[revPath.length - 1] = key;
            this.parent.onDelete(this, revPath);
        };
        return input;
    }

    // Arrays render as a table: one row per element, with remove and add buttons.
    function addArrayToForm(schema, container, parent, pathLen, value, allowMissing, typeName, fld) {
        if (isUnset(value)) {
            value = [];
        } else if (!Array.isArray(value)) {
            throw typeError(typeName, value, "array");
        }

        const table = makeTableContainer(container, pathLen);
        table.classList.add("array-table");
        const children = [];
        const input = new Input(parent, children, value);

        const elementFld = {
            name: fld.name,
            protoName: fld.protoName,
            type: fld.type,
            oneOfFields: [],
            isMessage: fld.isMessage,
            isEnum: fld.isEnum,
            isArray: false,
            isMap: false,
            isMapEntry: fld.isMap,
            isRequired: false,
        };

        // items that hold a message can be collapsed on their own
        const itemsCollapse = !fld.isMap && isContainerField(elementFld);
        // List items are addressed by index (renumbered when one is removed).
        // Map entries are addressed by key, so reordering keeps their state;
        // a new entry gets a placeholder until its key is set.
        const mapKeyName = fld.isMap ? schema.messageTypes[fld.type][0].name : null;
        const newItemRow = function(index, entry) {
            const row = newArrayRow(input);
            // read the parent's path now: it can change (map key rename, renumbering)
            const basePath = pathOf(container);
            row._container = container;
            row._isMapEntry = !!fld.isMap;
            if (fld.isMap) {
                row.dataset.path = entry && !isUnset(entry[mapKeyName]) ? mapEntryPath(basePath, entry[mapKeyName]) : basePath + "{#" + (tempEntrySeq++) + "}";
            } else {
                row.dataset.path = basePath + "[" + index + "]";
            }
            const cell = h("td", {class: "array-value"});
            row.appendChild(cell);
            if (itemsCollapse) {
                makeCollapsible(row, "item");
            }
            return {row: row, cell: cell};
        };

        for (let i = 0; i < value.length; i++) {
            const item = newItemRow(i, value[i]);
            table.appendChild(item.row);
            const child = addElementToForm(schema, item.cell, input, pathLen + 1, value[i], allowMissing, elementFld);
            child.row = item.row;
            children.push(child);
        }

        const addBtn = h("button", {type: "button", class: "btn btn-ghost btn-xs array-add"}, icon("plus", 14), "Add item");
        const addRow = h("tr", {class: "array-add-row"}, h("td", {colspan: "2"}, addBtn));
        table.appendChild(addRow);

        addBtn.addEventListener("click", () => {
            const elementVal = getInitialValue(schema, elementFld);
            const item = newItemRow(children.length, null);
            const newRow = item.row;
            addRow.before(newRow);
            const child = addElementToForm(schema, item.cell, input, pathLen + 1, elementVal, true, elementFld);
            child.row = newRow;
            children.push(child);
            input.onAdd(child, [], elementVal);
            // a new item starts open, even if an old item at this index was collapsed
            [newRow].concat(qsa("tr.collapsible", newRow)).forEach(r => setCollapsed(r, false));
            updateFormTools();
            if (fld.isMap) {
                // the key likely needs editing right away so keys stay unique
                const first = newRow.querySelector("input, textarea");
                if (first) {
                    first.focus();
                    first.scrollIntoView({block: "nearest"});
                }
            }
        });
        return input;
    }

    function newArrayRow(input) {
        const del = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Remove item", "data-tooltip": "Remove item"}, icon("x", 14));
        const row = h("tr", {class: "array_element"}, h("td", {class: "array-actions"}, del));
        del.addEventListener("click", () => {
            const children = input.children;
            const idx = children.findIndex(c => c.row === row);
            forgetValidationIn(row);
            const table = row.parentElement;
            row.remove();
            forgetCollapsedUnder(row.dataset.path || "");
            if (!row._isMapEntry && table && row._container) {
                renumberItems(table, pathOf(row._container));
            }
            if (table) {
                refreshCollapsed(table);
            }
            updateFormTools();
            if (idx < 0) {
                return;
            }
            input.onDelete(children[idx], []);
            children.splice(idx, 1);
        });
        return row;
    }

    // Messages render as a table with one row per field. Non-repeated fields
    // outside a oneof have a presence switch, or "*" if required.
    function addMessageToForm(schema, container, parent, pathLen, value, allowMissing, fld) {
        if (typeof value !== "object" || value === null || Array.isArray(value)) {
            throw typeError(fld.type, value, "object");
        }
        const fields = schema.messageTypes[fld.type];
        value = canonicalizeFields(value, fld.type, fields);

        const basePath = pathOf(container);
        const table = makeTableContainer(container, pathLen);
        const children = {};
        const input = new Input(parent, children, value);

        for (const currField of fields) {
            const row = h("tr", {class: "message_field"});
            row.dataset.path = basePath + "/" + currField.name;
            table.appendChild(row);
            row.appendChild(makeFieldLabelCell(currField, schema));
            if (isContainerField(currField)) {
                makeCollapsible(row, currField.protoName || currField.name, currField.isMap);
            }

            if (isOneOf(currField)) {
                const cell = h("td", {colspan: "2"});
                row.appendChild(cell);
                Object.assign(children, addOneOfFieldsToForm(schema, cell, input, pathLen, value, allowMissing, currField));
                continue;
            }

            let fldVal = value[currField.name];

            if (currField.isArray || currField.isMap) {
                const cell = h("td", {colspan: "2"});
                row.appendChild(cell);
                if (isUnset(fldVal)) {
                    fldVal = currField.isMap ? {} : [];
                    value[currField.name] = fldVal;
                }
                children[currField.name] = addElementToForm(schema, cell, input, pathLen + 1, fldVal, allowMissing, currField);
                continue;
            }

            const required = fld.isMapEntry || currField.isRequired;
            let checkbox = null;
            if (!fld.isMapEntry) {
                const cell = h("td", {class: "field-presence"});
                if (currField.isRequired) {
                    cell.appendChild(h("span", {class: "required", "data-tooltip": "Required", text: "*"}));
                } else {
                    checkbox = h("input", {
                        type: "checkbox",
                        class: "switch",
                        checked: !isUnset(fldVal),
                        "aria-label": "Set " + (currField.protoName || currField.name),
                        "data-tooltip": "Set or unset this field",
                    });
                    cell.appendChild(checkbox);
                }
                row.appendChild(cell);
            }

            const cell = h("td", {class: "field-value"});
            // attach first: nested rows find their path through the row
            row.appendChild(cell);
            if (isUnset(fldVal) && required) {
                if (allowMissing) {
                    fldVal = getInitialValue(schema, currField);
                    value[currField.name] = fldVal;
                } else {
                    throw new Error("value for required field " + currField.name + " is missing");
                }
            }
            let child;
            if (!currField.isRequired && currField.isMessage) {
                child = addOptionalMessage(schema, cell, input, pathLen + 1, fldVal, allowMissing, currField);
            } else {
                child = addElementToForm(schema, cell, input, pathLen + 1, fldVal, allowMissing, currField);
            }
            child.fld = currField;
            children[currField.name] = child;

            if (checkbox) {
                const theField = currField;
                const theBox = checkbox;
                theBox.addEventListener("change", () => {
                    forgetValidationIn(cell);
                    cell.replaceChildren();
                    const newVal = theBox.checked ? getInitialValue(schema, theField) : undefined;
                    const newChild = theField.isMessage
                        ? addOptionalMessage(schema, cell, input, pathLen + 1, newVal, true, theField)
                        : addElementToForm(schema, cell, input, pathLen + 1, newVal, true, theField);
                    newChild.fld = theField;
                    for (const k of Object.keys(children)) {
                        if (children[k].fld === theField) {
                            children[k] = newChild;
                            break;
                        }
                    }
                    input.onChange(newChild, [], newVal);
                    if (theBox.checked) {
                        // show what was just switched on
                        setCollapsed(row, false);
                        refreshCollapsed(cell);
                        const first = cell.querySelector("input:not([type=checkbox]):not([type=radio]), textarea, select");
                        if (first && !first.disabled) {
                            first.focus();
                        }
                    } else {
                        refreshCollapsed(row);
                    }
                    updateFormTools();
                });
            }
        }

        if (fields.length === 0) {
            table.appendChild(h("tr", null, h("td", {class: "empty_message", colspan: "3", text: "No fields"})));
        } else {
            // keep this input's value in step with changes below it
            input.onChange = function(child, revPath, val) {
                pushChildPath(child, this.children, revPath);
                if (revPath.length === 1) {
                    this.value[revPath[0]] = val;
                }
                this.parent.onChange(this, revPath, val);
            };
        }
        return input;
    }

    function addOneOfFieldsToForm(schema, container, parent, pathLen, value, allowMissing, oneof) {
        const table = h("table");
        const div = h("div", {class: "oneof"}, table);
        container.appendChild(div);
        const children = {};
        let foundValue = false;
        const selected = {};
        const radioName = "grpc_form_" + (radioSeq++);

        const clearPrevious = function() {
            if (isUnset(selected.field)) {
                return;
            }
            const siblings = parent.children;
            let otherKey;
            let otherCell;
            for (const j of Object.keys(siblings)) {
                if (siblings[j].fld && siblings[j].fld.name === selected.field) {
                    otherKey = j;
                    otherCell = siblings[j].cell;
                    break;
                }
            }
            const otherFld = oneof.oneOfFields.find(f => f.name === selected.field);
            if (!otherCell || !otherFld) {
                return;
            }
            forgetValidationIn(otherCell);
            otherCell.replaceChildren();
            const otherChild = otherFld.isMessage
                ? addOptionalMessage(schema, otherCell, parent, pathLen + 1, undefined, false, otherFld)
                : addElementToForm(schema, otherCell, parent, pathLen + 1, undefined, false, otherFld);
            otherChild.fld = otherFld;
            otherChild.cell = otherCell;
            siblings[otherKey] = otherChild;
            parent.onChange(otherChild, [], undefined);
            selected.field = undefined;
        };

        for (const fld of oneof.oneOfFields) {
            let fldVal;
            let isPresent = false;
            if (!foundValue) {
                fldVal = value[fld.name];
                if (!isUnset(fldVal)) {
                    isPresent = true;
                    foundValue = true;
                }
            }

            const row = h("tr", {class: "message_field"});
            row.dataset.path = pathOf(container) + "/" + fld.name;
            table.appendChild(row);
            row.appendChild(makeFieldLabelCell(fld, schema));
            if (isContainerField(fld)) {
                makeCollapsible(row, fld.protoName || fld.name, fld.isMap);
            }

            const radio = h("input", {type: "radio", name: radioName, value: fld.name, checked: isPresent, "aria-label": "Use " + (fld.protoName || fld.name)});
            if (isPresent) {
                selected.field = fld.name;
            }
            row.appendChild(h("td", {class: "oneof-radio"}, radio));

            const cell = h("td", {class: "field-value"});
            row.appendChild(cell);

            const child = fld.isMessage
                ? addOptionalMessage(schema, cell, parent, pathLen + 1, fldVal, allowMissing, fld)
                : addElementToForm(schema, cell, parent, pathLen + 1, fldVal, allowMissing, fld);
            children[fld.name] = child;
            child.fld = fld;
            child.cell = cell;

            radio.addEventListener("change", () => {
                clearPrevious();
                selected.field = fld.name;
                const newVal = getInitialValue(schema, fld);
                forgetValidationIn(cell);
                cell.replaceChildren();
                const newChild = fld.isMessage
                    ? addOptionalMessage(schema, cell, parent, pathLen + 1, newVal, true, fld)
                    : addElementToForm(schema, cell, parent, pathLen + 1, newVal, true, fld);
                newChild.fld = fld;
                newChild.cell = cell;
                const siblings = parent.children;
                for (const k of Object.keys(siblings)) {
                    if (siblings[k].fld === fld) {
                        siblings[k] = newChild;
                        break;
                    }
                }
                parent.onChange(newChild, [], newVal);
                setCollapsed(row, false);
                refreshCollapsed(div);
                updateFormTools();
            });
        }

        const noneRadio = h("input", {type: "radio", name: radioName, value: "", checked: !foundValue, "aria-label": "None"});
        noneRadio.addEventListener("change", () => {
            clearPrevious();
            refreshCollapsed(div);
            updateFormTools();
        });
        table.appendChild(h("tr", {class: "message_field"},
            h("td", {class: "oneof_none field-label", text: "None"}),
            h("td", {class: "oneof-radio"}, noneRadio),
            h("td")));
        return children;
    }

    // Returns value with all fields keyed by their JSON name (accepting proto
    // names too). Throws on unknown or duplicated fields.
    function canonicalizeFields(value, type, fields) {
        const newValue = {};
        const has = (o, k) => Object.prototype.hasOwnProperty.call(o, k);
        for (const currField of fields) {
            const list = isOneOf(currField) ? currField.oneOfFields : [currField];
            for (const f of list) {
                if (has(value, f.name)) {
                    newValue[f.name] = value[f.name];
                    delete value[f.name];
                }
            }
        }
        for (const currField of fields) {
            const list = isOneOf(currField) ? currField.oneOfFields : [currField];
            for (const f of list) {
                if (has(value, f.protoName)) {
                    if (has(newValue, f.name)) {
                        throw new Error("value for type " + type + " has redundant values: " + f.name + " and " + f.protoName);
                    }
                    newValue[f.name] = value[f.protoName];
                    delete value[f.protoName];
                }
            }
        }
        for (const p of Object.keys(value)) {
            throw new Error("value for type " + type + " has unrecognized field: " + p);
        }
        return Object.assign(value, newValue);
    }

    function isOneOf(fld) {
        return fld.type === "oneof" && !fld.isMessage;
    }

    // ----- collapsible sections -----
    //
    // Fields that hold a message, list, map or oneof, and list items that
    // hold a message, get a chevron. Collapsed rows hide their value and show
    // a one-line summary instead. Each row has a data-path (like
    // "/person/address" or "[2]/labels") so the collapsed state survives
    // rebuilding the form, per method, for this page load.

    const collapsedPaths = new Set();

    function pathOf(el) {
        const holder = el.closest("[data-path]");
        return holder ? holder.dataset.path : "";
    }

    function collapseKey(row) {
        return keyForPath(row.dataset.path);
    }

    function keyForPath(path) {
        return state.service + "." + state.method + " " + path;
    }

    let tempEntrySeq = 0;

    function mapEntryPath(basePath, key) {
        return basePath + "{" + JSON.stringify(String(key)) + "}";
    }

    // True if path is prefix itself or something inside it.
    function isUnderPath(path, prefix) {
        if (path === prefix) {
            return true;
        }
        if (!path.startsWith(prefix)) {
            return false;
        }
        const next = path.charAt(prefix.length);
        return next === "/" || next === "[" || next === "{";
    }

    function forgetCollapsedUnder(prefix) {
        if (!prefix) {
            return;
        }
        const keyPrefix = keyForPath("");
        for (const key of Array.from(collapsedPaths)) {
            if (key.startsWith(keyPrefix) && isUnderPath(key.slice(keyPrefix.length), prefix)) {
                collapsedPaths.delete(key);
            }
        }
    }

    // Gives row (and every row inside it) the path newPrefix in place of its
    // current one, carrying the collapsed state along.
    function movePaths(row, newPrefix) {
        const oldPrefix = row.dataset.path;
        if (oldPrefix === undefined || oldPrefix === newPrefix) {
            return;
        }
        const keyPrefix = keyForPath("");
        const moved = [];
        for (const key of Array.from(collapsedPaths)) {
            if (key.startsWith(keyPrefix)) {
                const path = key.slice(keyPrefix.length);
                if (isUnderPath(path, oldPrefix)) {
                    collapsedPaths.delete(key);
                    moved.push(newPrefix + path.slice(oldPrefix.length));
                }
            }
        }
        moved.forEach(p => collapsedPaths.add(keyForPath(p)));
        [row].concat(qsa("[data-path]", row)).forEach(el => {
            if (isUnderPath(el.dataset.path, oldPrefix)) {
                el.dataset.path = newPrefix + el.dataset.path.slice(oldPrefix.length);
            }
        });
    }

    // After a list item is removed, renumbers the remaining items 0..n-1.
    function renumberItems(table, basePath) {
        qsa(":scope > tr.array_element", table).forEach((r, i) => movePaths(r, basePath + "[" + i + "]"));
    }

    function isContainerField(f) {
        if (f.isArray || f.isMap || isOneOf(f)) {
            return true;
        }
        return !!f.isMessage && (!isWellKnown(f.type) || f.type === "google.protobuf.Any" || f.type === "google.protobuf.ListValue");
    }

    // label is the field name (or "item"). isMap picks "entries" wording.
    function makeCollapsible(row, label, isMap) {
        const isItem = row.classList.contains("array_element");
        row.classList.add("collapsible");
        row._label = label;
        row._isMap = !!isMap;
        const toggle = h("button", {type: "button", class: "collapse-toggle", "aria-expanded": "true"}, icon("chevron-down", 14));
        const summary = h("button", {type: "button", class: isItem ? "item-summary" : "field-summary", tabindex: "-1", "aria-hidden": "true"});
        row._toggle = toggle;
        row._summary = summary;
        if (isItem) {
            qs(".array-actions", row).prepend(toggle);
            qs(".array-value", row).appendChild(summary);
        } else {
            const labelCell = qs(".field-label", row);
            labelCell.prepend(toggle);
            labelCell.appendChild(summary);
        }
        toggle.addEventListener("click", e => {
            const collapse = !row.classList.contains("collapsed");
            setCollapsed(row, collapse);
            if (e.altKey) {
                // Alt-click applies to everything inside, too
                qsa("tr.collapsible", row).forEach(r => setCollapsed(r, collapse));
            }
        });
        summary.addEventListener("click", () => {
            setCollapsed(row, false);
            toggle.focus();
        });
        // restore the state from an earlier build of this form
        applyCollapsed(row, collapsedPaths.has(collapseKey(row)));
    }

    function applyCollapsed(row, on) {
        row.classList.toggle("collapsed", on);
        const name = row._label === "item" ? "item" : row._label;
        row._toggle.setAttribute("aria-expanded", on ? "false" : "true");
        row._toggle.setAttribute("aria-label", (on ? "Expand " : "Collapse ") + name);
        row._toggle.setAttribute("data-tooltip", on ? "Expand (Alt-click: everything inside)" : "Collapse (Alt-click: everything inside)");
    }

    // The element a collapsed row hides, or null if there's nothing to hide.
    function collapseContent(row) {
        let cell;
        if (row.classList.contains("array_element")) {
            cell = qs(":scope > .array-value", row);
        } else {
            cell = Array.from(row.children).find(td =>
                !td.classList.contains("field-label") && !td.classList.contains("field-presence") && !td.classList.contains("oneof-radio"));
        }
        if (!cell) {
            return null;
        }
        const content = Array.from(cell.children).find(c => !c.classList.contains("item-summary"));
        if (!content || content.classList.contains("null")) {
            return null;
        }
        return content;
    }

    function setCollapsed(row, on) {
        if (!row.classList.contains("collapsible")) {
            return;
        }
        if (on && !collapseContent(row)) {
            on = false;
        }
        applyCollapsed(row, on);
        if (on) {
            collapsedPaths.add(collapseKey(row));
            updateSummary(row);
        } else {
            collapsedPaths.delete(collapseKey(row));
        }
    }

    // Brings collapsed rows under root up to date: rows with nothing to
    // collapse open up, the rest get a fresh summary.
    function refreshCollapsed(root) {
        const rows = qsa("tr.collapsible", root);
        if (root.matches && root.matches("tr.collapsible")) {
            rows.unshift(root);
        }
        for (const row of rows) {
            if (!row.classList.contains("collapsed")) {
                continue;
            }
            if (collapseContent(row)) {
                updateSummary(row);
            } else {
                applyCollapsed(row, false);
            }
        }
    }

    function updateSummary(row) {
        const content = collapseContent(row);
        let text = content ? summarize(content, row._isMap) : "";
        if (row.classList.contains("array_element")) {
            const index = qsa(":scope > tr.array_element", row.parentElement).indexOf(row);
            text = "Item " + (index + 1) + (text ? " · " + text : "");
        }
        row._summary.textContent = text;
    }

    function summarize(content, isMap) {
        if (content.classList.contains("oneof")) {
            const radio = qs(":scope > table > tr > .oneof-radio > input:checked", content);
            if (!radio || !radio.value) {
                return "none set";
            }
            const name = qs(".field-name", radio.closest("tr"));
            return (name ? name.textContent : radio.value) + " set";
        }
        if (!content.classList.contains("nest")) {
            return "";
        }
        const table = content.firstElementChild;
        if (table.classList.contains("array-table")) {
            const n = qsa(":scope > tr.array_element", table).length;
            return isMap ? (n === 1 ? "1 entry" : n + " entries") : plural(n, "item");
        }
        const anyType = qs(":scope > tr > td > input[list]", table);
        if (anyType) {
            return anyType.value.trim() || "Any";
        }
        const rows = qsa(":scope > tr.message_field", table);
        let total = 0;
        let set = 0;
        for (const r of rows) {
            const presence = qs(":scope > .field-presence", r);
            if (!presence) {
                continue;
            }
            total++;
            const sw = qs(".switch", presence);
            if (!sw || sw.checked) {
                set++;
            }
        }
        return total ? set + " of " + total + " set" : plural(rows.length, "field");
    }

    const formTools = qs("#gu-form-tools");

    function updateFormTools() {
        if (formTools) {
            formTools.hidden = !qs("tr.collapsible", els.form);
        }
    }

    function setAllCollapsed(on) {
        qsa("tr.collapsible", els.form).forEach(r => setCollapsed(r, on));
    }

    qs("#gu-expand-all").addEventListener("click", () => setAllCollapsed(false));
    qs("#gu-collapse-all").addEventListener("click", () => setAllCollapsed(true));

    function makeTableContainer(container, pathLen) {
        if (pathLen === 0) {
            return container;
        }
        const table = h("table");
        container.appendChild(h("div", {class: "nest"}, table));
        return table;
    }

    function maybeMakeInputContainer(container, pathLen) {
        if (pathLen === 0) {
            // container is the root table: add a row and cell for the input
            const cell = h("td", {colspan: "3"});
            container.appendChild(h("tr", null, cell));
            return cell;
        }
        return container;
    }

    function makeFieldLabelCell(fld, schema) {
        let typeText = fld.type || "";
        if (fld.isMap) {
            const entry = schema.messageTypes[fld.type];
            typeText = "map<" + entry[0].type + ", " + entry[1].type + ">";
        } else if (fld.isArray) {
            typeText = "repeated " + typeText;
        }
        const name = h("div", {class: "field-name"}, h("span", {text: fld.protoName || fld.name}));
        if (fld.description) {
            name.appendChild(h("span", {
                class: "field-info",
                tabindex: "0",
                role: "img",
                "aria-label": fld.description,
                "data-tooltip": dedent(fld.description),
                "data-tooltip-mono": "",
            }, icon("info", 13)));
        }
        return h("td", {class: "field-label mono"},
            name,
            typeText ? h("div", {class: "field-type", text: typeText, title: typeText}) : null);
    }

    function addEnumToForm(schema, container, parent, value, fld) {
        const enumVals = schema.enumTypes[fld.type];
        let disabled = false;
        if (isUnset(value)) {
            value = fld.defaultVal;
            disabled = true;
        } else if (typeof value !== "string" && typeof value !== "number") {
            throw typeError(fld.type, value, "string or number");
        }

        const sel = h("select", {class: "select input-sm mono", disabled: disabled, "aria-label": fld.protoName || fld.name});
        const isNumber = typeof value === "number";
        let found = null;
        for (const ev of enumVals) {
            if (found === null && (isNumber ? ev.num === value : ev.name === value)) {
                found = ev.name;
            }
            sel.appendChild(h("option", {value: ev.name, text: ev.name}));
        }
        if (found === null) {
            throw new Error("Field " + fld.name + " of type enum " + fld.type + " has no such value: " + value);
        }
        sel.value = found;
        container.appendChild(sel);

        const input = new Input(parent, [], value);
        sel.addEventListener("change", () => {
            let v = sel.value;
            if (fld.type === "google.protobuf.NullValue" && v === "NULL") {
                v = null;
            }
            input.setValue(v);
        });
        return input;
    }

    function textInput(value, disabled, fld, extraClass) {
        return h("input", {
            type: "text",
            class: "input input-sm mono" + (extraClass ? " " + extraClass : ""),
            value: "" + value,
            disabled: disabled,
            spellcheck: "false",
            autocomplete: "off",
            "aria-label": fld.protoName || fld.name || fld.type,
        });
    }

    function addIntToForm(container, parent, value, fld, min, max) {
        let disabled = false;
        if (isUnset(value)) {
            value = fld.defaultVal;
            disabled = true;
        } else {
            if (typeof value !== "number") {
                throw typeError(fld.type, value, "number");
            }
            if (!isInt(value)) {
                throw new Error("value for type " + fld.type + " is not an integer: " + value);
            }
            if (value < min) {
                throw new Error("value for type " + fld.type + " is less than allowed min: " + value + " < " + min);
            }
            if (value > max) {
                throw new Error("value for type " + fld.type + " is greater than allowed max: " + value + " > " + max);
            }
        }
        const inp = textInput(value, disabled, fld);
        inp.inputMode = "numeric";
        container.appendChild(inp);

        const input = new Input(parent, [], value);
        bindValidation(inp, () => {
            const raw = inp.value.trim();
            const num = +raw;
            if (raw === "" || !isInt(num)) {
                throw new Error("Enter a whole number");
            }
            if (num < min) {
                throw new Error("Must be at least " + min);
            }
            if (num > max) {
                throw new Error("Must be at most " + max);
            }
            input.setValue(num);
        });
        return input;
    }

    function isInt(num) {
        // % returns a fractional remainder for non-whole numbers, so this
        // detects all integers (range is checked separately)
        return (num % 1) === 0;
    }

    function addStringIntToForm(container, parent, value, fld, min, max) {
        let disabled = false;
        if (isUnset(value)) {
            value = fld.defaultVal;
            disabled = true;
        } else {
            if (typeof value !== "string") {
                if (typeof value === "number") {
                    value = value.toString();
                } else {
                    throw typeError(fld.type, value, "string");
                }
            }
            if (!isStringInt(value)) {
                throw new Error("value for type " + fld.type + " is not a valid number: " + JSON.stringify(value));
            }
            if (compareStringInts(value, min) < 0) {
                throw new Error("value for type " + fld.type + " is less than allowed min: " + value + " < " + min);
            }
            if (compareStringInts(value, max) > 0) {
                throw new Error("value for type " + fld.type + " is greater than allowed max: " + value + " > " + max);
            }
        }
        const inp = textInput(value, disabled, fld);
        inp.inputMode = "numeric";
        container.appendChild(inp);

        const input = new Input(parent, [], value);
        bindValidation(inp, () => {
            const val = inp.value.trim();
            if (!isStringInt(val)) {
                throw new Error("Enter a whole number");
            }
            if (compareStringInts(val, min) < 0) {
                throw new Error("Must be at least " + min);
            }
            if (compareStringInts(val, max) > 0) {
                throw new Error("Must be at most " + max);
            }
            input.setValue(val);
        });
        return input;
    }

    function isStringInt(str) {
        if (str === "") {
            return false;
        }
        if (str.charAt(0) === "-") {
            str = str.slice(1);
        }
        return str.length > 0 && /^[0-9]+$/.test(str);
    }

    function compareStringInts(a, b) {
        let aNeg = false;
        let bNeg = false;
        if (a.charAt(0) === "-") {
            aNeg = true;
            a = a.slice(1);
        }
        if (b.charAt(0) === "-") {
            bNeg = true;
            b = b.slice(1);
        }
        if (aNeg !== bNeg) {
            return aNeg ? -1 : 1;
        }
        const sgn = aNeg ? -1 : 1;
        const padLen = a.length - b.length;
        if (padLen > 0) {
            b = "0".repeat(padLen) + b;
        } else if (padLen < 0) {
            a = "0".repeat(-padLen) + a;
        }
        if (a < b) {
            return -sgn;
        } else if (a > b) {
            return sgn;
        }
        return 0;
    }

    function addDoubleToForm(container, parent, value, fld) {
        let disabled = false;
        if (isUnset(value)) {
            value = fld.defaultVal;
            disabled = true;
        } else if (typeof value !== "number") {
            switch (value) {
                case "Infinity":
                    value = Infinity;
                    break;
                case "-Infinity":
                    value = -Infinity;
                    break;
                case "NaN":
                    value = NaN;
                    break;
                default:
                    throw typeError(fld.type, value, "number");
            }
        }
        const inp = textInput(value, disabled, fld);
        inp.inputMode = "decimal";
        container.appendChild(inp);

        const input = new Input(parent, [], value);
        bindValidation(inp, () => {
            let val = inp.value;
            let num = +val;
            if (val.trim() === "" || isNaN(num)) {
                val = val.trim().toLowerCase();
                // accept a few spellings of infinity and NaN
                switch (val) {
                    case "inf": case "+inf": case "infinity": case "+infinity": case "infinite": case "+infinite":
                        num = "Infinity";
                        break;
                    case "-inf": case "-infinity": case "-infinite":
                        num = "-Infinity";
                        break;
                    case "nan":
                        num = "NaN";
                        break;
                    default:
                        throw new Error("Enter a number");
                }
            }
            input.setValue(num);
        });
        return input;
    }

    function addBoolToForm(container, parent, value, fld) {
        let disabled = false;
        if (isUnset(value)) {
            value = fld.defaultVal;
            disabled = true;
        }
        if (typeof value !== "boolean") {
            throw typeError(fld.type, value, "boolean");
        }
        const input = new Input(parent, [], value);
        const name = "grpc_form_" + (radioSeq++);
        const div = h("div", {class: "segmented bool-input" + (disabled ? " disabled" : ""), role: "radiogroup", "aria-label": fld.protoName || fld.name || fld.type});
        for (const b of [true, false]) {
            const id = name + "_" + b;
            const inp = h("input", {type: "radio", name: name, value: String(b), id: id, checked: b === value, disabled: disabled});
            inp.addEventListener("change", () => input.setValue(b));
            div.appendChild(inp);
            div.appendChild(h("label", {for: id, text: String(b)}));
        }
        container.appendChild(div);
        return input;
    }

    function addStringToForm(container, parent, value, fld) {
        let disabled = false;
        if (isUnset(value)) {
            value = fld.defaultVal;
            disabled = true;
        }
        if (typeof value !== "string") {
            throw typeError(fld.type, value, "string");
        }
        const inp = h("textarea", {class: "input input-sm", rows: "1", disabled: disabled, "aria-label": fld.protoName || fld.name || fld.type});
        inp.value = value;
        container.appendChild(inp);

        const input = new Input(parent, [], value);
        bindValidation(inp, () => input.setValue(inp.value));
        return input;
    }

    function addBytesToForm(container, parent, value, fld) {
        let disabled = false;
        if (isUnset(value)) {
            value = fld.defaultVal;
            disabled = true;
        }
        if (typeof value !== "string") {
            throw typeError(fld.type, value, "string");
        }
        if (!isBase64(value)) {
            throw new Error("value for type " + fld.type + " is not a valid base64-encoded string: " + JSON.stringify(value));
        }

        const inp = h("textarea", {class: "input input-sm mono", rows: "1", disabled: disabled, placeholder: "base64", spellcheck: "false", "aria-label": (fld.protoName || fld.name || fld.type) + " (base64)"});
        inp.value = value;
        const fileInput = h("input", {type: "file", class: "sr-only", tabindex: "-1", disabled: disabled, "aria-hidden": "true"});
        const upload = h("button", {type: "button", class: "btn btn-outline btn-sm", disabled: disabled, "data-tooltip": "Load bytes from a file"}, icon("upload", 14), "File");
        upload.addEventListener("click", () => fileInput.click());
        container.appendChild(h("div", {class: "inline-row grpc-bytes-container"}, inp, upload, fileInput));

        const input = new Input(parent, [], value);
        fileInput.addEventListener("change", () => {
            const file = fileInput.files && fileInput.files[0];
            if (!file) {
                return;
            }
            const reader = new FileReader();
            reader.addEventListener("load", () => {
                const bytes = new Uint8Array(reader.result);
                let binary = "";
                const chunk = 0x8000;
                for (let i = 0; i < bytes.length; i += chunk) {
                    binary += String.fromCharCode.apply(null, bytes.subarray(i, i + chunk));
                }
                const b64 = btoa(binary);
                inp.value = b64;
                markValid(inp);
                input.setValue(b64);
                toast("Loaded " + file.name, {variant: "success", description: plural(bytes.length, "byte")});
            });
            reader.addEventListener("error", () => toast("Couldn't read " + file.name, {variant: "error"}));
            reader.readAsArrayBuffer(file);
            fileInput.value = "";
        });

        bindValidation(inp, () => {
            const str = inp.value.trim();
            if (!isBase64(str)) {
                throw new Error("Enter valid base64, or load a file");
            }
            input.setValue(str);
        });
        return input;
    }

    function isBase64(str) {
        // standard (+/) or web-safe (-_) alphabet, but not both
        let isStandard = false;
        let isWebsafe = false;
        for (let i = 0; i < str.length; i++) {
            const ch = str.charAt(i);
            if (/[A-Za-z0-9=]/.test(ch)) {
                continue;
            }
            if (ch === "+" || ch === "/") {
                if (isWebsafe) {
                    return false;
                }
                isStandard = true;
            } else if (ch === "-" || ch === "_") {
                if (isStandard) {
                    return false;
                }
                isWebsafe = true;
            } else {
                return false;
            }
        }
        return true;
    }

    const dateFormat = /^\d+-\d+-\d+T\d+:\d\d:\d\d(\.\d+)?Z(-?\d+:?\d\d)?$/;
    const timeFormat = /^\d+:\d\d(:\d\d(\.\d+)?)?(\s*(am|pm))?\s*((Z|GMT)?\s*(-|\+)?(\d+:?\d\d)?)?$/;

    function addTimestampToForm(container, parent, value, fld) {
        if (typeof value !== "string") {
            throw typeError(fld.type, value, "string");
        }
        if (!dateFormat.test(value) || !isFinite(new Date(value).getTime())) {
            throw new Error("value for type " + fld.type + " is not a valid timestamp string: " + JSON.stringify(value));
        }
        const parts = value.split("T", 2);
        const date = h("input", {type: "date", class: "input input-sm mono ts-date", value: parts[0], "aria-label": "Date"});
        const time = h("input", {type: "text", class: "input input-sm mono ts-time", value: parts[1], placeholder: "HH:MM:SSZ", spellcheck: "false", autocomplete: "off", "aria-label": "Time"});
        const now = h("button", {type: "button", class: "btn btn-outline btn-sm"}, "Now");
        container.appendChild(h("div", {class: "inline-row grpc-timestamp"}, date, time, now));

        const input = new Input(parent, [], value);
        const onTimeChange = function() {
            let timeStr = time.value.trim();
            if (!timeFormat.test(timeStr)) {
                throw new Error("Enter a time like 13:45:00Z");
            }
            // make sure there is a space before any am/pm
            timeStr = timeStr.replace("am", " am").replace("pm", " pm");
            if (!isFinite(new Date("2018-10-31T" + timeStr).getTime())) {
                throw new Error("Enter a time like 13:45:00Z");
            }
            const dateTime = new Date(date.value + "T" + timeStr);
            if (isFinite(dateTime.getTime())) {
                input.setValue(dateTime.toISOString());
            }
        };
        const onDateChange = function() {
            const d = date.value;
            if (!/^\d{4,}-\d{2}-\d{2}$/.test(d) || !isFinite(new Date(d + "T00:00:00Z").getTime())) {
                throw new Error("Enter a valid date");
            }
            const dateTime = new Date(d + "T" + time.value.trim());
            if (isFinite(dateTime.getTime())) {
                input.setValue(dateTime.toISOString());
            }
        };
        bindValidation(time, onTimeChange);
        bindValidation(date, onDateChange);
        date.addEventListener("change", () => checkElement(date, onDateChange));
        now.addEventListener("click", () => {
            const iso = new Date().toISOString();
            const split = iso.split("T", 2);
            date.value = split[0];
            time.value = split[1];
            markValid(date);
            markValid(time);
            input.setValue(iso);
        });
        return input;
    }

    function addDurationToForm(container, parent, value, fld) {
        if (typeof value !== "string") {
            throw typeError(fld.type, value, "string");
        }
        if (value.slice(-1) !== "s") {
            throw new Error("value for type " + fld.type + " is not a valid duration string: " + JSON.stringify(value));
        }
        const secs = +(value.slice(0, -1));
        if (!isFinite(secs)) {
            throw new Error("value for type " + fld.type + " is not a valid duration string: " + JSON.stringify(value));
        }
        const inp = textInput(secs, false, fld, "dur-num");
        inp.inputMode = "decimal";
        const units = [
            ["0.000000001", "nanoseconds"], ["0.000001", "microseconds"], ["0.001", "milliseconds"],
            ["1", "seconds"], ["60", "minutes"], ["3600", "hours"], ["86400", "days"], ["604800", "weeks"],
        ];
        const unit = h("select", {class: "select input-sm dur-unit", "aria-label": "Unit"},
            units.map(u => h("option", {value: u[0], text: u[1]})));
        unit.value = "1";
        container.appendChild(h("div", {class: "inline-row"}, inp, unit));

        const input = new Input(parent, [], value);
        const onChange = function() {
            const raw = inp.value.trim();
            let num = +raw;
            if (raw === "" || isNaN(num)) {
                throw new Error("Enter a number");
            }
            num = num * Number(unit.value);
            input.setValue(num.toFixed(9) + "s");
        };
        bindValidation(inp, onChange);
        unit.addEventListener("change", () => {
            try {
                onChange();
            } catch (ex) {
                // errors come from the number box, which shows them itself
            }
        });
        return input;
    }

    function addJSONToForm(container, parent, value, fld, mustBeObject) {
        if (mustBeObject && (typeof value !== "object" || value === null || Array.isArray(value))) {
            throw typeError(fld.type, value, "object");
        }
        const inp = h("textarea", {class: "input input-sm mono", rows: "3", spellcheck: "false", "aria-label": (fld.protoName || fld.name || fld.type) + " (JSON)"});
        inp.value = JSON.stringify(value);
        container.appendChild(h("div", {class: "json-entry"}, h("div", {class: "json-caption", text: "JSON"}), inp));

        const input = new Input(parent, [], value);
        bindValidation(inp, () => {
            let o;
            try {
                o = JSON.parse(inp.value);
            } catch (e) {
                throw new Error("Invalid JSON: " + e.message);
            }
            if (mustBeObject && (typeof o !== "object" || o === null || Array.isArray(o))) {
                throw typeError(fld.type, o, "object");
            }
            input.setValue(o);
        });
        return input;
    }

    function addAnyToForm(schema, container, parent, pathLen, value, allowMissing, fld) {
        if (typeof value !== "object" || value === null || Array.isArray(value)) {
            throw typeError(fld.type, value, "object");
        }
        let typeUrl = value["@type"];
        if (isUnset(typeUrl) && allowMissing) {
            typeUrl = "type.googleapis.com/google.protobuf.StringValue";
            value["@type"] = typeUrl;
        }
        if (typeof typeUrl !== "string") {
            throw new Error("value for type " + fld.type + " must have attribute '@type'");
        }
        const typeName = typeUrl.split("/").slice(-1)[0];
        if (typeName === "google.protobuf.Any") {
            throw new Error("Any message cannot directly contain an Any message");
        }

        const table = makeTableContainer(container, pathLen);
        const children = {};
        const input = new Input(parent, children, value);

        const inp = h("input", {type: "text", class: "input input-sm mono", list: "grpc-message-types", spellcheck: "false", autocomplete: "off", "aria-label": "@type"});
        inp.value = typeName;
        const typeRow = h("tr", {class: "message_field"},
            makeFieldLabelCell({name: "@type", protoName: "@type", type: ""}, schema),
            h("td", {colspan: "2"}, inp));
        table.appendChild(typeRow);

        const updateVal = function(typeName, allowMissing) {
            const wellKnown = isWellKnown(typeName);
            const knownType = wellKnown || Object.prototype.hasOwnProperty.call(schema.messageTypes, typeName);
            if (!knownType) {
                table.appendChild(h("tr", {class: "unknown"}, h("td"),
                    h("td", {colspan: "2", class: "unknown-type", text: "This type isn't in the schema, so its value is edited as JSON."})));
            }
            const cell = h("td", {colspan: "2"});
            table.appendChild(h("tr", {class: "message_field"},
                makeFieldLabelCell({name: "value", protoName: "value", type: typeName}, schema),
                cell));

            if (wellKnown) {
                input.anyValue = value["value"];
                if (isUnset(input.anyValue)) {
                    input.anyValue = defaultMessageValue(schema, typeName);
                    value["value"] = input.anyValue;
                }
            } else {
                input.anyValue = Object.assign({}, value);
                delete input.anyValue["@type"];
            }
            const valFld = {
                name: "value",
                type: typeName,
                oneOfFields: [],
                isMessage: true,
                isEnum: false,
                isArray: false,
                isMap: false,
                isRequired: false,
            };
            if (knownType) {
                input.child = addElementToForm(schema, cell, input, pathLen, input.anyValue, allowMissing, valFld);
                if (!wellKnown && allowMissing) {
                    // copy any defaults added for required fields back into value
                    Object.assign(value, input.anyValue);
                }
            } else {
                input.child = addJSONToForm(cell, input, input.anyValue, valFld, true);
            }
        };

        bindValidation(inp, () => {
            // drop the rows after @type (at the root, the table also has a header row before it)
            let next = typeRow.nextElementSibling;
            while (next) {
                const after = next.nextElementSibling;
                forgetValidationIn(next);
                next.remove();
                next = after;
            }
            for (const p of Object.keys(value)) {
                delete value[p];
            }
            const newType = inp.value.trim();
            if (!newType) {
                throw new Error("Enter a message type");
            }
            value["@type"] = "type.googleapis.com/" + newType;
            updateVal(newType, true);
            refreshCollapsed(table);
            updateFormTools();
            parent.onChange(input, [], value);
        });

        input.onChange = function(child, revPath, val) {
            const tn = inp.value.trim();
            if (isWellKnown(tn)) {
                revPath.push("value");
            } else if (revPath.length === 0) {
                // replacing the whole value: keep @type
                val = Object.assign({}, val);
                val["@type"] = "type.googleapis.com/" + tn;
            }
            this.parent.onChange(this, revPath, val);
        };
        input.onAdd = function(child, revPath, val) {
            if (isWellKnown(inp.value.trim())) {
                revPath.push("value");
            }
            this.parent.onAdd(this, revPath, val);
        };
        input.onDelete = function(child, revPath) {
            if (isWellKnown(inp.value.trim())) {
                revPath.push("value");
            }
            this.parent.onDelete(this, revPath);
        };

        updateVal(typeName, allowMissing);
        return input;
    }

    function addOptionalMessage(schema, container, parent, pathLen, value, allowMissing, fld) {
        if (isUnset(value)) {
            container.appendChild(h("div", {class: "null", text: "unset"}));
            return new Input(parent, [], undefined);
        }
        return addElementToForm(schema, container, parent, pathLen, value, allowMissing, fld);
    }

    function describeType(v) {
        if (v === null) {
            return "null";
        }
        if (Array.isArray(v)) {
            return "array";
        }
        return typeof v;
    }

    function typeError(type, val, expectedType) {
        const article = "aeiou".indexOf(expectedType.charAt(0)) !== -1 ? "an" : "a";
        return new Error("value for type " + type + " should be " + article + " " + expectedType + "; instead got " + describeType(val));
    }

    function Input(parent, children, value) {
        this.parent = parent;
        this.children = children;
        this.value = value;

        this.setValue = function(value) {
            // No-op changes still bubble up: a new map entry relies on that to
            // get added to the request with its default key.
            this.value = value;
            this.parent.onChange(this, [], value);
        };
        this.onAdd = function(child, revPath, value) {
            pushChildPath(child, this.children, revPath);
            this.parent.onAdd(this, revPath, value);
        };
        this.onChange = function(child, revPath, value) {
            pushChildPath(child, this.children, revPath);
            this.parent.onChange(this, revPath, value);
        };
        this.onDelete = function(child, revPath) {
            pushChildPath(child, this.children, revPath);
            this.parent.onDelete(this, revPath);
        };
    }

    function pushChildPath(child, children, path) {
        for (const p of Object.keys(children || {})) {
            if (children[p] === child) {
                path.push(Array.isArray(children) ? +p : p);
                return;
            }
        }
    }

    function newRootInput() {
        const root = new Input();
        root.onAdd = (child, revPath, val) => onInputChange(revPath.reverse(), val);
        root.onChange = (child, revPath, val) => onInputChange(revPath.reverse(), val);
        root.onDelete = (child, revPath) => onInputDelete(revPath.reverse());
        return root;
    }

    function getInitialValue(schema, fld) {
        if (fld.isMap) {
            return {};
        }
        if (fld.isArray) {
            return [];
        }
        if (fld.isMessage) {
            return defaultMessageValue(schema, fld.type);
        }
        if (!isUnset(fld.defaultVal)) {
            return fld.defaultVal;
        }
        if (fld.isEnum) {
            return schema.enumTypes[fld.type][0].name;
        }
        switch (fld.type) {
            case "int32": case "uint32": case "sint32": case "fixed32": case "sfixed32":
            case "double": case "float":
                return 0;
            case "int64": case "uint64": case "sint64": case "fixed64": case "sfixed64":
                return "0";
            case "string": case "bytes":
                return "";
            case "bool":
                return false;
            default:
                throw new Error("unknown non-message non-enum type: " + fld.type);
        }
    }

    // The starting value of a message: every field that isn't declared
    // optional is switched on with its default value. Oneofs and Any fields
    // stay unset (they need a choice), and a message type already being
    // filled further up is left out, so recursive types end.
    function defaultMessageValue(schema, type, seen) {
        const messageTypes = schema && schema.messageTypes;
        if (isWellKnown(type) || !messageTypes || !messageTypes[type]) {
            return getInitialMessageValue(type);
        }
        seen = seen || new Set();
        seen.add(type);
        const out = {};
        for (const f of messageTypes[type]) {
            if (isOneOf(f) || f.isOptional || f.type === "google.protobuf.Any") {
                continue;
            }
            if (f.isMessage && !f.isArray && !f.isMap) {
                if (!seen.has(f.type)) {
                    out[f.name] = defaultMessageValue(schema, f.type, seen);
                }
            } else {
                out[f.name] = getInitialValue(schema, f);
            }
        }
        seen.delete(type);
        return out;
    }

    // ---------------------------------------------------------------------
    // Fake data
    //
    // Fills a request with made-up values. Each field's name (and type) hints
    // at what it holds: an "email" gets an email address, a "created_at" a
    // recent time, a "page_size" a small number. Fields it can't guess get a
    // random value of their type. Optional fields are only filled when they
    // are already switched on.
    // ---------------------------------------------------------------------

    const fake = (function() {
        const FIRST = ["Ada", "Grace", "Alan", "Linus", "Margaret", "Ken", "Barbara", "Dennis", "Radia", "Tim", "Katherine", "Guido", "Frances", "Edsger", "Hedy", "Niklaus"];
        const LAST = ["Lovelace", "Hopper", "Turing", "Torvalds", "Hamilton", "Thompson", "Liskov", "Ritchie", "Perlman", "Lee", "Johnson", "Rossum", "Allen", "Dijkstra", "Lamarr", "Wirth"];
        const WORDS = ["alpha", "bravo", "cedar", "delta", "ember", "falcon", "garnet", "harbor", "indigo", "juniper", "kestrel", "lumen", "maple", "nimbus", "orbit", "pebble", "quartz", "river", "summit", "tundra", "umber", "velvet", "willow", "zephyr"];
        const SENTENCES = [
            "Quick check that everything works end to end.",
            "Requested by the support team after the last release.",
            "This is a sample value generated by gRPC UI.",
            "Please ship this before the end of the week.",
            "Follow up with the customer about the delayed order.",
            "Imported from the nightly batch job.",
        ];
        const PLACES = [
            {city: "San Francisco", region: "CA", country: "United States", code: "US", zip: "94103", tz: "America/Los_Angeles"},
            {city: "New York", region: "NY", country: "United States", code: "US", zip: "10001", tz: "America/New_York"},
            {city: "London", region: "England", country: "United Kingdom", code: "GB", zip: "EC1A 1BB", tz: "Europe/London"},
            {city: "Berlin", region: "Berlin", country: "Germany", code: "DE", zip: "10115", tz: "Europe/Berlin"},
            {city: "Tokyo", region: "Tokyo", country: "Japan", code: "JP", zip: "100-0001", tz: "Asia/Tokyo"},
            {city: "Toronto", region: "ON", country: "Canada", code: "CA", zip: "M5H 2N2", tz: "America/Toronto"},
            {city: "Sydney", region: "NSW", country: "Australia", code: "AU", zip: "2000", tz: "Australia/Sydney"},
        ];
        const STREETS = ["Main St", "Oak Ave", "Market St", "Elm St", "Park Rd", "High St", "Maple Dr", "Lake View Blvd"];
        const COMPANIES = ["Blue Harbor Labs", "Cedar & Co", "Summit Analytics", "Nimbus Systems", "Orbit Logistics", "Juniper Health"];
        const ROLES = ["Software Engineer", "Product Manager", "Designer", "Data Analyst", "Support Lead", "Account Executive"];
        const STATUSES = ["active", "pending", "completed", "archived"];
        const COLORS = ["#3b82f6", "#10b981", "#f59e0b", "#ef4444", "#8b5cf6", "#14b8a6"];
        const CURRENCIES = ["USD", "EUR", "GBP", "JPY", "CAD"];
        const LOCALES = ["en-US", "en-GB", "de-DE", "fr-FR", "ja-JP", "es-ES"];
        const PERSONISH = /user|person|customer|author|owner|member|contact|employee|account|profile|player|patient|student|actor|people|recipient|sender/i;
        const PLACEHOLDER_ENUM = /(^|_)(UNSPECIFIED|UNKNOWN|INVALID|UNSET|NONE|DEFAULT)$/i;

        const rand = n => Math.floor(Math.random() * n);
        const pick = a => a[rand(a.length)];
        const between = (lo, hi) => lo + rand(hi - lo + 1);
        const cap = w => w.charAt(0).toUpperCase() + w.slice(1);
        const hex = n => Array.from({length: n}, () => "0123456789abcdef"[rand(16)]).join("");
        const uuid = () => hex(8) + "-" + hex(4) + "-4" + hex(3) + "-" + "89ab"[rand(4)] + hex(3) + "-" + hex(12);
        const words = n => Array.from({length: n}, () => pick(WORDS));
        const base64 = n => btoa(String.fromCharCode(...Array.from({length: n}, () => rand(256))));
        const DAY = 86400 * 1000;

        // the field's name as snake_case words, e.g. "createdAt" -> "created_at"
        function norm(name) {
            return String(name || "").replace(/([a-z0-9])([A-Z])/g, "$1_$2").replace(/[^A-Za-z0-9]+/g, "_").toLowerCase().replace(/^_|_$/g, "");
        }

        // a person and a place per message, so a message's fields agree with
        // each other (the email matches the name, the city the country)
        function newContext(typeName, fields) {
            const first = pick(FIRST);
            const last = pick(LAST);
            return {
                typeName: typeName || "",
                names: new Set((fields || []).map(f => norm(f.protoName || f.name))),
                first: first,
                last: last,
                place: pick(PLACES),
                user: (first + "." + last).toLowerCase(),
            };
        }

        function timeMS(n) {
            if (/expir|until|deadline|due|ends?_|_end|valid_to|not_after/.test(n)) {
                return Date.now() + between(1, 60) * DAY;
            }
            if (/birth|dob/.test(n)) {
                return Date.UTC(between(1960, 2004), rand(12), between(1, 28));
            }
            return Date.now() - rand(30 * DAY);
        }

        const isTimeName = n => /(^|_)(at|on|time|timestamp|date|datetime|ts|epoch|since|until|deadline|birthday|dob)$|^(created|updated|modified|deleted|expires?|started|ended|last_seen|last_login)/.test(n);

        function fakeString(n, ctx) {
            const last = n.split("_").pop();
            if (/(^|_)e?mail(_address)?$/.test(n)) {
                return ctx.user + "@example.com";
            }
            if (/phone|mobile|(^|_)tel$|telephone|fax/.test(n)) {
                return "+1-555-01" + String(rand(100)).padStart(2, "0");
            }
            if (/(^|_)(first|given)_?name$|forename|middle_name/.test(n)) {
                return ctx.first;
            }
            if (/(^|_)(last|family)_?name$|surname/.test(n)) {
                return ctx.last;
            }
            if (/(^|_)(full|display|real|legal|contact)_name$/.test(n) || (n === "name" && PERSONISH.test(ctx.typeName))) {
                return ctx.first + " " + ctx.last;
            }
            if (/user_?name|(^|_)login$|handle|nick_?name|screen_name|(^|_)alias$/.test(n)) {
                return ctx.user.replace(".", "_") + rand(100);
            }
            if (/password|passwd|passphrase|(^|_)pin$/.test(n)) {
                return cap(pick(WORDS)) + "-" + pick(WORDS) + "-" + between(100, 999) + "!";
            }
            if (/token|api_key|access_key|secret|signature|nonce|(^|_)key$/.test(n)) {
                return /page_token|cursor/.test(n) ? base64(12) : hex(32);
            }
            if (/uuid|guid/.test(n) || last === "id" || last === "ids") {
                return uuid();
            }
            if (/image|avatar|photo|picture|icon|thumbnail|logo/.test(n)) {
                return "https://example.com/images/" + pick(WORDS) + ".png";
            }
            if (/url|uri|link|href|website|homepage|endpoint|callback/.test(n)) {
                return "https://example.com/" + words(2).join("/");
            }
            if (/domain|hostname|(^|_)host$/.test(n)) {
                return pick(WORDS) + ".example.com";
            }
            if (/ipv6/.test(n)) {
                return "2001:db8::" + hex(4);
            }
            if (/(^|_)ip(_address|v4)?$|ip_addr/.test(n)) {
                return "192.0.2." + between(1, 254);
            }
            if (/mac_address/.test(n)) {
                return Array.from({length: 6}, () => hex(2)).join(":");
            }
            if (/street|address_line|line_?1|line_?2|(^|_)address$/.test(n)) {
                return between(1, 999) + " " + pick(STREETS);
            }
            if (/city|town|locality/.test(n)) {
                return ctx.place.city;
            }
            if (/province|region|county/.test(n) || (/(^|_)state$/.test(n) && (ctx.names.has("city") || /address|location|place/i.test(ctx.typeName)))) {
                return ctx.place.region;
            }
            if (/country_code|country_iso|(^|_)country$/.test(n) && /code|iso/.test(n)) {
                return ctx.place.code;
            }
            if (/country|nation/.test(n)) {
                return ctx.place.country;
            }
            if (/zip|postal|post_code|postcode/.test(n)) {
                return ctx.place.zip;
            }
            if (/time_?zone|(^|_)tz$/.test(n)) {
                return ctx.place.tz;
            }
            if (/locale|(^|_)lang(uage)?(_code)?$/.test(n)) {
                return pick(LOCALES);
            }
            if (/currency/.test(n)) {
                return pick(CURRENCIES);
            }
            if (/colou?r/.test(n)) {
                return pick(COLORS);
            }
            if (/company|organi[sz]ation|(^|_)org(_name)?$|employer|business|vendor|merchant|brand/.test(n)) {
                return pick(COMPANIES);
            }
            if (/job_title|position|occupation|(^|_)role$/.test(n)) {
                return pick(ROLES);
            }
            if (isTimeName(n)) {
                const iso = new Date(timeMS(n)).toISOString();
                return /(^|_)date$|birth|dob/.test(n) ? iso.slice(0, 10) : iso.replace(/\.\d+Z$/, "Z");
            }
            if (/title|subject|headline|caption|(^|_)heading$/.test(n)) {
                return words(between(2, 4)).map(cap).join(" ");
            }
            if (/description|summary|bio|about|comment|note|body|text|message|content|details|reason|instructions|feedback|review/.test(n)) {
                return pick(SENTENCES);
            }
            if (/slug|permalink/.test(n)) {
                return words(3).join("-");
            }
            if (/file_?name/.test(n)) {
                return pick(WORDS) + "." + pick(["pdf", "png", "csv", "json", "txt"]);
            }
            if (/(^|_)(path|dir|directory|folder)$/.test(n)) {
                return "/var/data/" + words(2).join("/");
            }
            if (/mime|content_type|media_type/.test(n)) {
                return pick(["application/json", "text/plain", "image/png"]);
            }
            if (/version/.test(n)) {
                return between(0, 3) + "." + between(0, 20) + "." + between(0, 9);
            }
            if (/status|(^|_)state$/.test(n)) {
                return pick(STATUSES);
            }
            if (/hash|checksum|(^|_)sha|md5|digest|etag|fingerprint/.test(n)) {
                return hex(40);
            }
            if (/sku/.test(n)) {
                return "SKU-" + between(10000, 99999);
            }
            if (/(^|_)code$|coupon|promo|voucher/.test(n)) {
                return Array.from({length: 6}, () => "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"[rand(32)]).join("");
            }
            if (/query|search|keyword|(^|_)term$|(^|_)q$/.test(n)) {
                return pick(WORDS);
            }
            if (/(^|_)(type|kind|category|tag|tags|topic|group|channel|label)$/.test(n)) {
                return pick(WORDS);
            }
            if (last === "name" || n === "name") {
                return words(2).map(cap).join(" ");
            }
            // no idea: a random value
            return pick(WORDS) + "-" + between(1000, 9999);
        }

        // a number for the field, as a JS number (or null if the name gives
        // no hint)
        function numberHint(n, isFloat) {
            if (/(^|_)lat(itude)?$/.test(n)) {
                return +(Math.random() * 180 - 90).toFixed(6);
            }
            if (/(^|_)(lng|lon|long|longitude)$/.test(n)) {
                return +(Math.random() * 360 - 180).toFixed(6);
            }
            if (/(^|_)age$/.test(n)) {
                return between(18, 80);
            }
            if (/(^|_)year$/.test(n)) {
                return between(1990, new Date().getFullYear());
            }
            if (/(^|_)month$/.test(n)) {
                return between(1, 12);
            }
            if (/(^|_)day$/.test(n)) {
                return between(1, 28);
            }
            if (/(^|_)hours?$/.test(n)) {
                return between(0, 23);
            }
            if (/(^|_)(minutes?|seconds?)$/.test(n)) {
                return between(0, 59);
            }
            if (/(^|_)port$/.test(n)) {
                return between(1024, 65535);
            }
            if (/page_size|per_page|(^|_)limit$|max_results|batch_size|(^|_)size$/.test(n)) {
                return pick([10, 20, 25, 50]);
            }
            if (/(^|_)page(_number|_num)?$/.test(n)) {
                return between(1, 5);
            }
            if (/offset|(^|_)skip$/.test(n)) {
                return between(0, 10) * 10;
            }
            if (/percent|pct/.test(n)) {
                return isFloat ? +(Math.random() * 100).toFixed(1) : between(0, 100);
            }
            if (/ratio|(^|_)rate$|probability|weight|confidence/.test(n)) {
                return isFloat ? +Math.random().toFixed(3) : between(0, 100);
            }
            if (/score|rating|stars/.test(n)) {
                return isFloat ? +(1 + Math.random() * 4).toFixed(1) : between(1, 5);
            }
            if (/price|amount|cost|total|balance|fee|salary|subtotal|tax|revenue|budget/.test(n)) {
                // integer amounts are usually cents (or micros)
                return isFloat ? +(1 + Math.random() * 999).toFixed(2) : between(100, 99999);
            }
            if (/count|quantity|(^|_)qty$|(^|_)num(_|$)|number_of|(^|_)n$|retries|attempts/.test(n)) {
                return between(1, 10);
            }
            if (/duration|timeout|ttl|interval|delay|elapsed|latency/.test(n)) {
                return /ms$|millis/.test(n) ? between(50, 5000) : between(1, 3600);
            }
            if (isTimeName(n)) {
                const ms = timeMS(n);
                return /ms$|millis/.test(n) ? ms : Math.floor(ms / 1000);
            }
            if (/(^|_)id$|_ids?$/.test(n)) {
                return between(1, 100000);
            }
            return null;
        }

        const intRange = t => t === "uint32" || t === "fixed32" ? [0, MAX_UINT32] : [MIN_INT32, MAX_INT32];

        function fakeScalar(schema, f, ctx) {
            const n = norm(f.protoName || f.name);
            if (f.isEnum) {
                const vals = (schema.enumTypes[f.type] || []);
                const real = vals.filter(v => !PLACEHOLDER_ENUM.test(v.name));
                const choices = real.length ? real : vals;
                return choices.length ? pick(choices).name : getInitialValue(schema, f);
            }
            switch (f.type) {
                case "string": case "google.protobuf.StringValue":
                    return fakeString(n, ctx);
                case "bytes": case "google.protobuf.BytesValue":
                    return base64(/hash|sha|digest|key|signature/.test(n) ? 32 : between(8, 16));
                case "bool": case "google.protobuf.BoolValue":
                    return Math.random() < 0.5;
                case "double": case "float": case "google.protobuf.DoubleValue": case "google.protobuf.FloatValue": {
                    const v = numberHint(n, true);
                    return v !== null ? v : +(Math.random() * 1000).toFixed(2);
                }
                case "int64": case "sint64": case "sfixed64": case "google.protobuf.Int64Value":
                case "uint64": case "fixed64": case "google.protobuf.UInt64Value": {
                    let v = numberHint(n, false);
                    if (v === null) {
                        v = between(1, 100000);
                    }
                    if (/uint|fixed64/.test(f.type) && !/sfixed/.test(f.type)) {
                        v = Math.abs(v);
                    }
                    return String(Math.round(v));
                }
                case "google.protobuf.Int32Value": case "google.protobuf.UInt32Value":
                case "int32": case "sint32": case "sfixed32": case "uint32": case "fixed32": {
                    const t = f.type === "google.protobuf.Int32Value" ? "int32" : f.type === "google.protobuf.UInt32Value" ? "uint32" : f.type;
                    const [lo, hi] = intRange(t);
                    let v = numberHint(n, false);
                    if (v === null) {
                        v = between(1, 1000);
                    }
                    if (v > hi && isTimeName(n)) {
                        // milliseconds don't fit: use seconds
                        v = Math.floor(v / 1000);
                    }
                    return Math.max(lo, Math.min(hi, Math.round(v)));
                }
                case "google.protobuf.Timestamp":
                    return new Date(timeMS(n)).toISOString().replace(/\.\d+Z$/, "Z");
                case "google.protobuf.Duration": {
                    const v = numberHint(n, false);
                    return (v !== null && v > 0 && v < 1e6 ? Math.round(/ms$|millis/.test(n) ? v / 1000 : v) || 1 : between(1, 3600)) + "s";
                }
                case "google.protobuf.Value":
                    return fakeString(n, ctx);
                case "google.protobuf.Struct": {
                    const obj = {};
                    obj[pick(WORDS)] = pick(WORDS);
                    obj.count = between(1, 10);
                    return obj;
                }
                default:
                    return getInitialValue(schema, f);
            }
        }

        // a fake value for field f; cur is the field's current value
        function fakeField(schema, f, cur, seen, depth) {
            if (f.isMap) {
                const entry = schema.messageTypes[f.type] || [];
                const out = {};
                const keys = cur && typeof cur === "object" ? Object.keys(cur) : [];
                const count = keys.length || between(1, 2);
                const ctx = newContext(f.type, entry);
                for (let i = 0; i < count; i++) {
                    let k = keys[i];
                    if (k === undefined && entry[0]) {
                        // name the key after the map field ("labels" -> a label)
                        const kf = Object.assign({}, entry[0], {protoName: (f.protoName || f.name).replace(/s$/, "")});
                        k = String(fakeScalar(schema, kf, ctx));
                        if (Object.prototype.hasOwnProperty.call(out, k)) {
                            k = k + "_" + i;
                        }
                    }
                    const vf = Object.assign({}, entry[1], {protoName: (f.protoName || f.name).replace(/s$/, "")});
                    out[k] = entry[1] ? fakeField(schema, vf, cur && cur[k], seen, depth + 1) : "";
                }
                return out;
            }
            if (f.isArray) {
                const elem = Object.assign({}, f, {isArray: false, protoName: (f.protoName || f.name).replace(/(ies)$/, "y").replace(/([^s])s$/, "$1")});
                if (elem.type === "google.protobuf.Any" || (elem.isMessage && !isWellKnown(elem.type) && (seen.has(elem.type) || depth > 5))) {
                    // an Any needs its type picked by hand
                    return Array.isArray(cur) ? cur : [];
                }
                const items = Array.isArray(cur) && cur.length ? cur : new Array(between(1, 3)).fill(undefined);
                return items.map(c => fakeField(schema, elem, c, seen, depth + 1)).filter(v => v !== undefined);
            }
            if (f.type === "google.protobuf.ListValue") {
                return words(between(1, 3));
            }
            if (f.type === "google.protobuf.Any") {
                return cur;
            }
            if (f.isMessage && !isWellKnown(f.type)) {
                return fakeMessage(schema, f.type, cur, seen, depth + 1);
            }
            return fakeScalar(schema, f, f.ctx || newContext("", []));
        }

        function fakeMessage(schema, type, cur, seen, depth) {
            const fields = schema.messageTypes[type];
            if (!fields) {
                return isWellKnown(type) ? fakeScalar(schema, {name: "", type: type}, newContext("", [])) : (cur || {});
            }
            cur = cur && typeof cur === "object" && !Array.isArray(cur) ? cur : {};
            seen = seen || new Set();
            seen.add(type);
            const ctx = newContext(type, fields);
            const out = {};
            const has = k => !isUnset(cur[k]);
            for (const f of fields) {
                if (isOneOf(f)) {
                    let choice = f.oneOfFields.find(c => has(c.name));
                    if (!choice && !f.isOptional) {
                        const ok = f.oneOfFields.filter(c => !(c.isMessage && seen.has(c.type)) && c.type !== "google.protobuf.Any");
                        choice = ok.length ? pick(ok) : undefined;
                    }
                    if (choice) {
                        out[choice.name] = fakeField(schema, Object.assign({}, choice, {ctx: ctx}), cur[choice.name], seen, depth);
                    }
                    continue;
                }
                if (f.isOptional && !has(f.name)) {
                    continue;
                }
                if (f.isMessage && !f.isArray && !f.isMap && !isWellKnown(f.type) && !has(f.name) && (seen.has(f.type) || depth > 5)) {
                    // a recursive field that's off stays off
                    continue;
                }
                const v = fakeField(schema, Object.assign({}, f, {ctx: ctx}), cur[f.name], seen, depth);
                if (v !== undefined) {
                    out[f.name] = v;
                }
            }
            seen.delete(type);
            return out;
        }

        // Values for {{$name}}: a new one each time it is used.
        const digits = n => Array.from({length: n}, () => rand(10)).join("");
        const dynamic = {
            uuid: {desc: "A random UUID", make: uuid},
            email: {desc: "An email address at example.com", make: () => newContext().user + "." + hex(4) + "@example.com"},
            username: {desc: "A user name", make: () => newContext().user.replace(".", "_") + "_" + hex(4)},
            firstName: {desc: "A first name", make: () => pick(FIRST)},
            lastName: {desc: "A last name", make: () => pick(LAST)},
            fullName: {desc: "A first and last name", make: () => pick(FIRST) + " " + pick(LAST)},
            phone: {desc: "A phone number", make: () => "+1555" + digits(7)},
            password: {desc: "A password with letters, digits and a symbol", make: () => cap(pick(WORDS)) + "-" + pick(WORDS) + "-" + between(100, 999) + "!"},
            randomInt: {desc: "A whole number from 1 to 1,000,000", make: () => String(between(1, 1000000))},
            randomString: {desc: "12 random hex digits (0-9, a-f)", make: () => hex(12)},
            word: {desc: "A random word", make: () => pick(WORDS)},
            timestamp: {desc: "The time now, in seconds since 1970", make: () => String(Math.floor(Date.now() / 1000))},
            timestampMs: {desc: "The time now, in milliseconds since 1970", make: () => String(Date.now())},
            isoTimestamp: {desc: "The time now, like 2026-01-02T03:04:05Z", make: () => new Date().toISOString().replace(/\.\d+Z$/, "Z")},
            date: {desc: "Today's date, like 2026-01-02", make: () => new Date().toISOString().slice(0, 10)},
        };

        return {
            dynamic: dynamic,
            // a fake request for the schema, based on the current one
            request: function(schema, current) {
                if (schema.requestStream) {
                    const items = Array.isArray(current) && current.length ? current : [undefined];
                    return items.map(c => fakeMessage(schema, schema.requestType, c, new Set(), 0));
                }
                if (isWellKnown(schema.requestType)) {
                    return fakeScalar(schema, {name: "", type: schema.requestType}, newContext("", []));
                }
                return fakeMessage(schema, schema.requestType, current, new Set(), 0);
            },
        };
    })();

    function fillWithFakeData() {
        if (!state.schemaReady || !state.schema) {
            return;
        }
        if (!onlyIfValid()) {
            return;
        }
        let req;
        try {
            req = fake.request(state.schema, state.request);
        } catch (e) {
            if (debug) {
                console.trace(e);
            }
            toast("Couldn't make fake data", {variant: "error", description: e.message});
            return;
        }
        updateJSONRequest(req);
        try {
            validateJSON();
        } catch (e) {
            markInvalid(els.raw, e.message);
            reqTabs.select("json", true);
            toast("The fake data didn't fit the form", {variant: "error", description: e.message});
        }
    }

    function getInitialMessageValue(messageType) {
        switch (messageType) {
            case "google.protobuf.Timestamp":
                return "1970-01-01T00:00:00Z";
            case "google.protobuf.Duration":
                return "0s";
            case "google.protobuf.Int32Value": case "google.protobuf.UInt32Value":
            case "google.protobuf.DoubleValue": case "google.protobuf.FloatValue":
                return 0;
            case "google.protobuf.Int64Value": case "google.protobuf.UInt64Value":
                return "0";
            case "google.protobuf.StringValue": case "google.protobuf.BytesValue":
                return "";
            case "google.protobuf.BoolValue":
                return false;
            case "google.protobuf.ListValue":
                return [];
            default:
                return {};
        }
    }

    function isWellKnown(t) {
        switch (t) {
            case "google.protobuf.Int32Value": case "google.protobuf.UInt32Value":
            case "google.protobuf.Int64Value": case "google.protobuf.UInt64Value":
            case "google.protobuf.DoubleValue": case "google.protobuf.FloatValue":
            case "google.protobuf.StringValue": case "google.protobuf.BytesValue":
            case "google.protobuf.BoolValue": case "google.protobuf.Timestamp":
            case "google.protobuf.Duration": case "google.protobuf.Value":
            case "google.protobuf.Struct": case "google.protobuf.ListValue":
            case "google.protobuf.Any":
                return true;
            default:
                return false;
        }
    }

    // Changes from the form are applied to the request object here, then
    // the JSON is regenerated.
    function onInputChange(path, value) {
        if (debug) {
            console.log("changing " + JSON.stringify(path) + " to " + JSON.stringify(value));
        }
        if (path.length === 0) {
            state.request = value;
        } else {
            updateRequestObject(path, state.request, value);
        }
        updateJSONRequest(state.request);
    }

    function onInputDelete(path) {
        if (debug) {
            console.log("deleting " + JSON.stringify(path));
        }
        removeFromRequestObject(path, state.request);
        updateJSONRequest(state.request);
    }

    function updateRequestObject(path, req, value) {
        if (path.length === 1) {
            req[path[0]] = value;
        } else {
            updateRequestObject(path.slice(1), req[path[0]], value);
        }
    }

    function removeFromRequestObject(path, req) {
        if (path.length === 1) {
            if (Array.isArray(req)) {
                req.splice(path[0], 1);
            } else {
                delete req[path[0]];
            }
        } else {
            removeFromRequestObject(path.slice(1), req[path[0]]);
        }
    }

    const MAX_INT64 = "9223372036854775807";
    const MIN_INT64 = "-9223372036854775808";
    const MAX_UINT64 = "18446744073709551615";
    const MAX_INT32 = 2147483647;
    const MIN_INT32 = -2147483648;
    const MAX_UINT32 = 4294967295;

    // ---------------------------------------------------------------------
    // Validation
    //
    // An input registers a validator with bindValidation. When it gets
    // focus it becomes "the element being validated"; its validator runs
    // when it loses focus, or before another element takes over, or before
    // an invoke or a tab switch. Validators throw an Error with a message
    // to show, and are responsible for pushing the new value into the form.
    // ---------------------------------------------------------------------

    let validation = null;

    function bindValidation(el, func) {
        el.addEventListener("focus", () => setValidation(el, func));
        el.addEventListener("blur", () => onElementBlur(el));
    }

    function setValidation(el, func) {
        if (validation && validation.element === el) {
            return;
        }
        checkValidation();
        validation = {element: el, func: func};
    }

    function onElementBlur(el) {
        if (document.activeElement !== el && validation && validation.element === el) {
            checkValidation();
            validation = null;
        }
    }

    function checkElement(el, func) {
        let err = "";
        try {
            func(el);
        } catch (ex) {
            if (debug) {
                console.trace(ex);
            }
            err = ex && ex.message ? ex.message : String(ex);
        }
        if (err) {
            markInvalid(el, err);
        } else {
            markValid(el);
        }
        return !err;
    }

    // Runs the current validator. Returns true if the element is valid.
    function checkValidation() {
        if (!validation) {
            return true;
        }
        if (!validation.element.isConnected) {
            validation = null;
            return true;
        }
        return checkElement(validation.element, validation.func);
    }

    function markInvalid(el, msg) {
        el.classList.add("invalid-input");
        el.setAttribute("aria-invalid", "true");
        el.dataset.error = msg;
        if (el.dataset.errorInline === "false") {
            return;
        }
        let m = el._errEl;
        if (!m) {
            m = h("div", {class: "field-error", role: "alert"});
            el._errEl = m;
            const hostEl = el.closest(".inline-row") || el;
            hostEl.after(m);
        }
        m.textContent = msg;
    }

    function markValid(el) {
        el.classList.remove("invalid-input");
        el.removeAttribute("aria-invalid");
        delete el.dataset.error;
        if (el._errEl) {
            el._errEl.remove();
            el._errEl = null;
        }
    }

    // Drops the pending validator if its element is inside el (about to be removed).
    function forgetValidationIn(el) {
        if (validation && el.contains(validation.element)) {
            validation = null;
        }
    }

    // Opens any collapsed sections around el.
    function revealField(el) {
        let row = el.closest("tr.collapsed");
        while (row) {
            setCollapsed(row, false);
            row = row.parentElement.closest("tr.collapsed");
        }
    }

    function focusInvalid(el) {
        el.scrollIntoView({block: "center", behavior: "smooth"});
        el.focus({preventScroll: true});
    }

    // Returns true if the form is valid. Otherwise shows the first problem.
    function onlyIfValid() {
        if (!checkValidation()) {
            const el = validation.element;
            focusInvalid(el);
            toast("Fix the highlighted field first", {variant: "error", description: el.dataset.error});
            return false;
        }
        // fields the server reported (see markServerFieldErrors) are shown,
        // but don't block: the server decides again on the next call
        const bad = qsa(".invalid-input", rootEl).find(el => !serverFieldErrors.includes(el) &&
            (el.getClientRects().length > 0 || (el.closest("tr.collapsed") && !el.closest("[hidden]"))));
        if (bad) {
            revealField(bad);
            focusInvalid(bad);
            toast("Fix the highlighted field first", {variant: "error", description: bad.dataset.error});
            return false;
        }
        return true;
    }

    // ---------------------------------------------------------------------
    // JSON and grpcurl views
    // ---------------------------------------------------------------------

    function updateJSONRequest(req) {
        const json = JSON.stringify(req, null, 2);
        els.raw.value = json === undefined ? "" : json;
        markValid(els.raw);
        updateCurlCommand(json);
        scheduleDraftSave();
    }

    function validateJSON() {
        const json = els.raw.value;
        updateCurlCommand(json);
        let obj;
        try {
            obj = JSON.parse(json);
        } catch (e) {
            throw new Error("Invalid JSON: " + e.message);
        }
        rebuildRequestForm(obj, false);
        scheduleDraftSave();
    }

    bindValidation(els.raw, validateJSON);
    // JSON typed in the editor counts as a draft as soon as it parses
    els.raw.addEventListener("input", () => scheduleDraftSave());

    function parseTimeout() {
        const v = els.timeout.value.trim();
        if (!v) {
            return undefined;
        }
        const n = Number(v);
        return Number.isFinite(n) && n > 0 ? n : undefined;
    }

    function updateCurlCommand(json) {
        if (json === undefined) {
            json = els.raw.value;
        }
        if (!state.service) {
            els.grpcurl.textContent = "";
            return;
        }
        const parts = ["grpcurl"];
        if (grpcurlOptions) {
            parts.push(grpcurlOptions);
        }
        const t = parseTimeout();
        if (t) {
            parts.push("-max-time " + t);
        }
        // the command has the variables' values, so it works when pasted
        let vars = new Map();
        try {
            vars = resolveVars();
        } catch (e) {
            // variables aren't set up yet while the page starts
        }
        for (const m of substituteMetadata(effectiveMetadata(), vars)) {
            parts.push("-H " + shellQuote(m.name + ": " + m.value));
        }
        if (vars.size && json && json.indexOf("{{") >= 0) {
            try {
                json = JSON.stringify(substitute(JSON.parse(json), vars), null, 2);
            } catch (e) {
                // invalid JSON: show it as typed
            }
        }
        parts.push("-d " + shellQuote(json || "{}"));
        parts.push(target ? shellQuote(target) : "HOST:PORT");
        parts.push(state.service + "/" + state.method);
        els.grpcurl.textContent = parts.join(" \\\n  ");
    }

    els.timeout.dataset.errorInline = "false";
    bindValidation(els.timeout, () => {
        const v = els.timeout.value.trim();
        if (!v) {
            return;
        }
        const n = Number(v);
        if (Number.isNaN(n)) {
            throw new Error("The timeout must be a number of seconds");
        }
        if (n <= 0) {
            throw new Error("The timeout must be more than zero");
        }
    });
    els.timeout.addEventListener("input", () => updateCurlCommand());

    qs("#gu-json-format").addEventListener("click", () => {
        try {
            els.raw.value = JSON.stringify(JSON.parse(els.raw.value), null, 2);
        } catch (e) {
            toast("Can't format invalid JSON", {variant: "error", description: e.message});
        }
    });

    function wireCopy(btn, getText, what) {
        btn.addEventListener("click", async () => {
            const ok = await copyText(getText());
            if (ok) {
                btn.replaceChildren(icon("check", 13), "Copied");
                setTimeout(() => btn.replaceChildren(icon("copy", 13), "Copy"), 1500);
            } else {
                toast("Couldn't copy " + what, {variant: "error"});
            }
        });
    }

    wireCopy(qs("#gu-json-copy"), () => els.raw.value, "the JSON");
    wireCopy(qs("#gu-curl-copy"), () => els.grpcurl.textContent, "the command");

    // ---------------------------------------------------------------------
    // Invoke and response
    // ---------------------------------------------------------------------

    let lastResponseText = "";
    let respTab = "body";

    wireCopy(els.respCopy, () => lastResponseText, "the response");

    function resetResponse() {
        els.respStatus.replaceChildren();
        els.respCopy.hidden = true;
        lastResponseText = "";
        els.response.replaceChildren(h("div", {class: "gu-empty"},
            icon("send", 28),
            h("p", {class: "gu-empty-title", text: "No response yet"}),
            h("p", {class: "gu-empty-desc"}, "Press ", h("kbd", {class: "kbd", text: IS_MAC ? "⌘↵" : "Ctrl ↵"}), " or Invoke to send the request.")));
    }

    // The response panel of each method, kept while another method is
    // shown, so a method's last response is still there when you go back.
    const responseViews = new Map(); // "service.method" -> view
    const responseKey = (svc, method) => svc + "." + method;

    function saveResponseView(svc, method) {
        if (live) {
            // a running call stops when you leave its method
            responseViews.delete(responseKey(svc, method));
            return;
        }
        responseViews.set(responseKey(svc, method), {
            status: Array.from(els.respStatus.childNodes),
            body: Array.from(els.response.childNodes),
            copyHidden: els.respCopy.hidden,
            text: lastResponseText,
        });
    }

    function restoreResponseView(svc, method) {
        const v = responseViews.get(responseKey(svc, method));
        if (!v) {
            return false;
        }
        els.respStatus.replaceChildren(...v.status);
        els.response.replaceChildren(...v.body);
        els.respCopy.hidden = v.copyHidden;
        lastResponseText = v.text;
        return true;
    }

    // Runs render, which draws into the response panel, for a response to
    // the given method. If another method is shown by now, it draws into
    // that method's kept view instead.
    function showResponseFor(svc, method, render) {
        if (state.service === svc && state.method === method) {
            render();
            return;
        }
        const shown = {response: els.response, respStatus: els.respStatus, respCopy: els.respCopy, text: lastResponseText};
        els.response = h("div");
        els.respStatus = h("div");
        els.respCopy = h("button", {hidden: true});
        try {
            render();
            responseViews.set(responseKey(svc, method), {
                status: Array.from(els.respStatus.childNodes),
                body: Array.from(els.response.childNodes),
                copyHidden: els.respCopy.hidden,
                text: lastResponseText,
            });
        } finally {
            els.response = shown.response;
            els.respStatus = shown.respStatus;
            els.respCopy = shown.respCopy;
            lastResponseText = shown.text;
        }
    }

    function showResponseLoading() {
        els.respStatus.replaceChildren(h("span", {class: "badge badge-outline"}, icon("loader", 12, "spin"), "Sending"));
        els.respCopy.hidden = true;
        els.response.replaceChildren(h("div", {class: "gu-empty", "aria-busy": "true"},
            icon("loader", 24, "spin"),
            h("p", {class: "gu-empty-desc", text: "Waiting for the response…"})));
    }

    function setInvoking(on) {
        state.invoking = on;
        els.invoke.disabled = on || !state.schemaReady;
        els.invokeLabel.textContent = on ? "Sending…" : "Invoke";
    }

    let invokeWaiting = false;
    async function invoke() {
        if (live) {
            // while a live call runs, Invoke sends the form's messages on it
            liveSend();
            return;
        }
        if (state.invoking || !state.schemaReady || !state.service) {
            return;
        }
        if (settingsState !== "ready") {
            if (invokeWaiting) {
                return;
            }
            const seq = state.loadSeq;
            invokeWaiting = true;
            const problem = await settingsForSending();
            invokeWaiting = false;
            if (problem) {
                toast("The call wasn't sent", {variant: "error", description: problem});
                return;
            }
            if (live || state.invoking || !state.schemaReady || seq !== state.loadSeq) {
                return; // something else is shown or running by now
            }
        }
        // field errors the server reported last time don't block sending
        clearServerFieldErrors();
        if (!onlyIfValid()) {
            return;
        }
        const service = state.service;
        const method = state.method;
        const timeout = parseTimeout();
        // {{variables}} are filled in here; the form keeps them as written
        const vars = resolveVars();
        const missing = new Set();
        const original = substitute(state.request === undefined ? null : state.request, vars, missing);
        const data = Array.isArray(original) ? original : [original];
        const metadata = substituteMetadata(effectiveMetadata().map(m => ({name: m.name, value: m.value})), vars, missing);
        const snapshot = currentRequestSnapshot().request;
        warnMissing(missing);

        const historyItem = {
            request: {
                timeout_seconds: timeout,
                metadata: metadata.map(m => Object.assign({}, m)),
                data: JSON.parse(JSON.stringify(original === undefined ? null : original)),
            },
            // request.metadata is everything that was sent, inherited headers
            // included; ownMetadata is just this request's own rows, which is
            // what saving the entry as a saved request may keep
            ownMetadata: ownRequestHeaders(),
            service: service,
            method: method,
            startTime: new Date().toISOString(),
        };
        Object.assign(historyItem, historyContext(state.request));

        const mi = methodInfo(service, method);
        if (streamKind(mi)) {
            invokeLive({service, method, mi, timeout, metadata, data, original, historyItem});
            return;
        }

        setInvoking(true);
        showResponseLoading();
        const start = performance.now();
        try {
            const resp = await api(invokeURI + "/" + service + "." + method, {
                method: "POST",
                body: {timeout_seconds: timeout, metadata: metadata, data: data},
            });
            const ms = performance.now() - start;
            showResponseFor(service, method, () => {
                renderResponse(resp || {}, ms, methodInfo(service, method));
                offerPasskeyFlow(service, method, snapshot, resp);
                annotateResponse(service, method, resp || {});
            });
            addHistory(Object.assign(historyItem, {durationMS: ms, responseData: historyResponseData(resp || {})}));
        } catch (e) {
            const ms = performance.now() - start;
            if (debug) {
                console.trace(e);
            }
            showResponseFor(service, method, () => renderFailure(e, ms));
            addHistory(Object.assign(historyItem, {durationMS: ms, failureStatus: e.status ? "HTTP " + e.status : "network error"}));
        } finally {
            setInvoking(false);
        }
    }

    function renderFailure(e, ms) {
        els.respStatus.replaceChildren(
            h("span", {class: "badge badge-destructive", text: e.status ? "HTTP " + e.status : "Failed"}),
            h("span", {class: "gu-resp-meta", text: formatDuration(ms)}));
        els.respCopy.hidden = true;
        lastResponseText = "";
        els.response.replaceChildren(alertBox("destructive", "The request didn't go through", e.message));
    }

    function renderResponse(resp, ms, mi) {
        const err = resp.error;
        const msgs = resp.responses || [];
        const headers = resp.headers || [];
        const trailers = resp.trailers || [];

        const badge = err
            ? h("span", {class: "badge badge-destructive", "data-tooltip": "gRPC status code " + err.code, text: err.name})
            : h("span", {class: "badge badge-success", text: "OK"});
        els.respStatus.replaceChildren(badge, h("span", {class: "gu-resp-meta", text: formatDuration(ms) + " · " + plural(msgs.length, "message")}));

        const bodies = msgs.filter(m => !m.isError).map(m => m.message);
        lastResponseText = JSON.stringify(bodies.length === 1 && !(mi && mi.serverStream) ? bodies[0] : bodies, null, 2);
        els.respCopy.hidden = bodies.length === 0;

        // tabs
        const tabList = h("div", {class: "tabs-list", role: "tablist", id: "gu-resp-tabs", "aria-label": "Response view"},
            h("button", {type: "button", role: "tab", class: "tab", dataset: {tab: "body"}, "aria-selected": "false"}, "Body"),
            h("button", {type: "button", role: "tab", class: "tab", dataset: {tab: "headers"}, "aria-selected": "false"}, "Headers", h("span", {class: "tab-count", text: String(headers.length)})),
            h("button", {type: "button", role: "tab", class: "tab", dataset: {tab: "trailers"}, "aria-selected": "false"}, "Trailers", h("span", {class: "tab-count", text: String(trailers.length)})));
        qs('[data-tab="' + respTab + '"]', tabList).setAttribute("aria-selected", "true");

        const bodyPanel = h("div", {dataset: {panel: "body"}, role: "tabpanel"});
        if (resp.requests && resp.requests.total !== resp.requests.sent) {
            bodyPanel.appendChild(h("div", {class: "resp-section"}, alertBox("warning",
                "Only " + resp.requests.sent + " of " + resp.requests.total + " request messages were accepted",
                "The server ended the call before the client finished sending.")));
        }
        if (err) {
            const box = alertBox("destructive", err.name + " (code " + err.code + ")", err.message !== err.name ? err.message : "");
            const details = err.details || [];
            if (details.length) {
                const body = qs(".alert-body", box);
                body.appendChild(h("div", {class: "alert-title", style: {marginTop: "6px"}, text: "Details"}));
                details.forEach(d => body.appendChild(codeBlock(d.message)));
            }
            bodyPanel.appendChild(h("div", {class: "resp-section"}, box));
        }
        if (msgs.length === 0) {
            if (!err) {
                bodyPanel.appendChild(h("p", {class: "muted text-sm", text: "The server sent no response messages."}));
            }
        } else if (msgs.length === 1 && !(mi && mi.serverStream)) {
            bodyPanel.appendChild(h("div", {class: "resp-section"}, messageBlock(msgs[0], 0)));
        } else {
            const section = h("div", {class: "resp-section"});
            msgs.forEach((m, i) => section.appendChild(h("div", {class: "msg-card"},
                h("div", {class: "msg-head"}, h("span", {text: "Message " + (i + 1)}), m.isError ? h("span", {class: "badge badge-destructive", text: "error"}) : null),
                messageBlock(m, i))));
            bodyPanel.appendChild(section);
        }

        const headersPanel = h("div", {dataset: {panel: "headers"}, role: "tabpanel"}, kvTable(headers, "No response headers."));
        const trailersPanel = h("div", {dataset: {panel: "trailers"}, role: "tabpanel"}, kvTable(trailers, "No response trailers."));
        const panels = h("div", null, bodyPanel, headersPanel, trailersPanel);
        els.response.replaceChildren(tabList, panels);
        createTabs(tabList, panels, {onChange: name => respTab = name});
    }

    // ----- what a response says about itself -----

    // Form inputs marked with field errors from the last response.
    let serverFieldErrors = [];

    function clearServerFieldErrors() {
        serverFieldErrors.forEach(el => el.isConnected && markValid(el));
        serverFieldErrors = [];
    }

    // The form row path of a field path from a server, such as
    // "post_to.postcode" → "/delivery/postTo/postcode"
    // or "items[2].name" → "/items[2]/name": the request schema turns proto
    // names into the form's (JSON) names, and a field in a oneof (including
    // the hidden oneof of an optional field) sits under the oneof's row.
    // Returns "" if the schema has no such field.
    function formPathFor(schema, path) {
        let type = schema.requestType;
        let cur = "";
        for (const part of pathParts(path)) {
            if (typeof part === "number") {
                cur += "[" + part + "]";
                continue;
            }
            let found = null;
            let oneof = null;
            const match = x => x.protoName === part || x.name === part;
            const loose = x => nameKey(x.protoName || "") === nameKey(part) || nameKey(x.name) === nameKey(part);
            for (const test of [match, loose]) {
                for (const f of (schema.messageTypes || {})[type] || []) {
                    if (isOneOf(f)) {
                        const c = (f.oneOfFields || []).find(test);
                        if (c) {
                            found = c;
                            oneof = f;
                            break;
                        }
                    } else if (test(f)) {
                        found = f;
                        break;
                    }
                }
                if (found) {
                    break;
                }
            }
            if (!found) {
                return "";
            }
            cur += (oneof ? "/" + oneof.name : "") + "/" + found.name;
            type = found.type;
        }
        return cur;
    }

    // Marks the request form's fields named by field errors: the input of
    // the field's own row. Returns the errors it found no input for (such
    // as an error on a whole message, or a field not in the form).
    function markServerFieldErrors(list) {
        const schema = state.schema;
        if (!schema) {
            return list;
        }
        const unmatched = [];
        for (const x of list) {
            const p = formPathFor(schema, x.field || "");
            const row = p ? qsa("[data-path]", els.form).find(r => r.dataset.path === p) : null;
            const input = row ? qsa("input:not([type=checkbox]):not([type=radio]), select, textarea", row)
                .find(el => el.closest("[data-path]") === row && !el.closest(".field-presence")) : null;
            if (!input) {
                unmatched.push(x);
                continue;
            }
            // show what's collapsed above it
            for (let r = row; r; r = r.parentElement && r.parentElement.closest("tr[data-path]")) {
                if (r.classList.contains("collapsed")) {
                    setCollapsed(r, false);
                }
            }
            const msg = violationText(x) || "invalid";
            markInvalid(input, input.dataset.error && serverFieldErrors.includes(input) ? input.dataset.error + "; " + msg : msg);
            if (!serverFieldErrors.includes(input)) {
                serverFieldErrors.push(input);
                input.addEventListener("input", () => {
                    markValid(input);
                    serverFieldErrors = serverFieldErrors.filter(el => el !== input);
                }, {once: true});
            }
        }
        if (serverFieldErrors.length) {
            serverFieldErrors[0].scrollIntoView({block: "nearest"});
        }
        return unmatched;
    }

    // Adds to a rendered response: which oneof case came back, field
    // errors (also marked on the form), and for UNAUTHENTICATED, flows
    // that get a new token.
    function annotateResponse(service, method, resp) {
        const status = els.respStatus;
        const panel = qs('[data-panel="body"]', els.response);
        const shown = state.service === service && state.method === method;
        const msgs = (resp.responses || []).filter(m => !m.isError);
        const msg = msgs.length === 1 ? msgs[0].message : undefined;

        // the oneof case badges go right after the status badge, wherever
        // that is by the time the schema is known: on screen, or in the kept
        // view of a method switched away from
        const anchor = status.firstChild;
        const addCases = schema => {
            const badges = oneofCases(schema, schema.responseType, msg).map(c => h("span",
                {class: "badge badge-outline mono", "data-tooltip": "The case of oneof " + c.oneof + " that came back", text: c.oneof + ": " + c.field}));
            if (!badges.length || !anchor) {
                return;
            }
            const kept = responseViews.get(responseKey(service, method));
            if (anchor.isConnected) {
                anchor.after(...badges);
            } else if (kept && kept.status.includes(anchor)) {
                kept.status.splice(kept.status.indexOf(anchor) + 1, 0, ...badges);
            }
        };
        if (msg && typeof msg === "object") {
            if (shown && state.schema) {
                addCases(state.schema);
            } else {
                methodSchema(service, method).then(addCases).catch(() => {});
            }
        }

        const err = resp.error;
        const violations = msg !== undefined ? findViolations(msg) : findViolations(err && (err.details || []).map(d => d.message), true);
        if (violations.length && panel) {
            const unmatched = shown ? markServerFieldErrors(violations) : violations;
            const marked = violations.length - unmatched.length;
            panel.prepend(h("div", {class: "resp-section"}, h("div", {class: "alert alert-warning", role: "status"}, icon("alert", 16),
                h("div", {class: "alert-body"},
                    h("div", {class: "alert-title", text: plural(violations.length, "field error") + (marked ? " · " + marked + " marked on the form" : "")}),
                    violationList(violations)))));
        }

        if (err && grpcCodeName(err) === "UNAUTHENTICATED" && panel) {
            const refresh = rpcFlows.filter(f => f.flow && f.flow.offerOnUnauthenticated);
            if (refresh.length) {
                const btns = refresh.slice(0, 3).map(f => {
                    const b = h("button", {type: "button", class: "btn btn-primary btn-xs"}, icon("play", 12), "Run “" + f.name + "” and send again");
                    b.addEventListener("click", async () => {
                        const end = await runRpcFlow(f);
                        if (end && end.kind === "success" && state.service === service && state.method === method) {
                            const open = qs("dialog[open]", ROOT);
                            if (open) {
                                open.close();
                            }
                            invoke();
                        }
                    });
                    return b;
                });
                panel.prepend(h("div", {class: "resp-section"}, h("div", {class: "notice pk-offer"}, icon("key", 16),
                    h("span", {text: "Not signed in, or the token expired."}), h("div", {class: "gu-spacer"}), ...btns)));
            }
        }
    }

    function messageBlock(m, i) {
        if (m.isError) {
            return alertBox("destructive", "Couldn't decode message " + (i + 1), typeof m.message === "string" ? m.message : JSON.stringify(m.message));
        }
        return codeBlock(m.message);
    }

    function historyResponseData(resp) {
        const result = {};
        if (resp.error) {
            result.error = {name: resp.error.name, code: resp.error.code};
        }
        result.responseMsgCount = resp.responses ? resp.responses.length : 0;
        return result;
    }


    // ---------------------------------------------------------------------
    // Live calls
    //
    // Streaming methods run as live calls (see streams.go): responses show up
    // as they arrive, and for client and bidirectional streams the call stays
    // open so more messages can be sent. Send (or Invoke) sends the request
    // form's messages; Finish sending half-closes the call.
    // ---------------------------------------------------------------------

    function liveURL(call, op) {
        return call.url + "?op=" + op + (call.id ? "&id=" + encodeURIComponent(call.id) : "");
    }

    function canSend(call) {
        return !!call && !call.ended && call.mi.clientStream && !call.halfClosed;
    }

    function updateInvokeButton() {
        const call = live;
        if (!call) {
            els.invokeLabel.textContent = "Invoke";
            els.invoke.disabled = state.invoking || !state.schemaReady;
            return;
        }
        if (canSend(call)) {
            els.invokeLabel.textContent = call.sending ? "Sending…" : "Send";
            els.invoke.disabled = !call.id || call.sending || !state.schemaReady;
        } else {
            els.invokeLabel.textContent = "Receiving…";
            els.invoke.disabled = true;
        }
        if (call.view) {
            const v = call.view;
            v.send.hidden = v.finish.hidden = !call.mi.clientStream || call.halfClosed;
            v.send.disabled = els.invoke.disabled;
            v.finish.disabled = !call.id;
            v.hint.textContent = canSend(call)
                ? "The call is open. Send sends the form's messages again."
                : call.mi.clientStream ? "Sending is finished. Waiting for the server to end the call." : "Receiving messages as the server sends them.";
        }
    }

    function scrollParent(el) {
        for (let p = el.parentElement; p; p = p.parentElement) {
            const o = getComputedStyle(p).overflowY;
            if (o === "auto" || o === "scroll") {
                return p;
            }
        }
        return document.scrollingElement;
    }

    function buildLiveView(call) {
        const send = h("button", {type: "button", class: "btn btn-primary btn-xs"}, icon("send", 13), "Send");
        const finish = h("button", {type: "button", class: "btn btn-outline btn-xs"}, icon("check", 13), "Finish sending");
        const cancel = h("button", {type: "button", class: "btn btn-ghost btn-xs"}, icon("square", 12), "Cancel");
        send.addEventListener("click", () => liveSend());
        finish.addEventListener("click", () => liveFinish());
        cancel.addEventListener("click", () => liveCancel());
        const hint = h("span", {class: "muted text-sm"});
        const controls = h("div", {class: "gu-live-bar"}, h("span", {class: "gu-live-dot", "aria-hidden": "true"}), hint, h("div", {class: "gu-spacer"}), send, finish, cancel);

        const headersCount = h("span", {class: "tab-count", text: "0"});
        const trailersCount = h("span", {class: "tab-count", text: "0"});
        const tabList = h("div", {class: "tabs-list", role: "tablist", "aria-label": "Response view"},
            h("button", {type: "button", role: "tab", class: "tab", dataset: {tab: "body"}, "aria-selected": "false"}, "Messages"),
            h("button", {type: "button", role: "tab", class: "tab", dataset: {tab: "headers"}, "aria-selected": "false"}, "Headers", headersCount),
            h("button", {type: "button", role: "tab", class: "tab", dataset: {tab: "trailers"}, "aria-selected": "false"}, "Trailers", trailersCount));
        qs('[data-tab="' + respTab + '"]', tabList).setAttribute("aria-selected", "true");
        const notices = h("div", {class: "gu-live-notices"});
        const timeline = h("div", {class: "gu-live-timeline", "aria-live": "polite"});
        const bodyPanel = h("div", {dataset: {panel: "body"}, role: "tabpanel"}, notices, timeline);
        const headersPanel = h("div", {dataset: {panel: "headers"}, role: "tabpanel"}, kvTable([], "No response headers yet."));
        const trailersPanel = h("div", {dataset: {panel: "trailers"}, role: "tabpanel"}, kvTable([], "Trailers arrive when the call ends."));
        const panels = h("div", null, bodyPanel, headersPanel, trailersPanel);

        els.respCopy.hidden = true;
        lastResponseText = "";
        els.response.replaceChildren(controls, tabList, panels);
        createTabs(tabList, panels, {onChange: name => respTab = name});
        call.view = {controls, send, finish, cancel, hint, timeline, notices, headersPanel, trailersPanel, headersCount, trailersCount};
        updateLiveStatus(call);
        updateInvokeButton();
    }

    function updateLiveStatus(call) {
        if (!call.visible) {
            return;
        }
        const counts = call.sentCount + " sent · " + call.received.length + " received";
        let badge;
        if (!call.ended) {
            badge = h("span", {class: "badge badge-outline gu-live-badge"}, h("span", {class: "gu-live-dot"}), call.id ? "Live" : "Opening");
        } else if (call.failure) {
            badge = h("span", {class: "badge badge-destructive", text: call.failure.status ? "HTTP " + call.failure.status : "Failed"});
        } else if (call.error) {
            badge = h("span", {class: "badge badge-destructive", "data-tooltip": "gRPC status code " + call.error.code, text: call.error.name});
        } else {
            badge = h("span", {class: "badge badge-success", text: "OK"});
        }
        const parts = [counts];
        if (call.ended) {
            parts.unshift(formatDuration(call.durationMS));
        }
        els.respStatus.replaceChildren(badge, h("span", {class: "gu-resp-meta", text: parts.join(" · ")}));
    }

    function appendLiveMessage(call, dir, n, ms, block, isError) {
        if (!call.visible) {
            return;
        }
        const tl = call.view.timeline;
        const sc = scrollParent(tl);
        const atBottom = sc.scrollHeight - sc.scrollTop - sc.clientHeight < 48;
        tl.appendChild(h("div", {class: "msg-card gu-live-msg gu-live-" + dir},
            h("div", {class: "msg-head"},
                icon(dir === "sent" ? "arrow-up" : "arrow-down", 13),
                h("span", {text: (dir === "sent" ? "Sent " : "Received ") + n}),
                isError ? h("span", {class: "badge badge-destructive", text: "error"}) : null,
                h("span", {class: "gu-spacer"}),
                h("span", {class: "mono", "data-tooltip": "Time since the call started", text: "+" + formatDuration(ms)})),
            block));
        if (atBottom) {
            sc.scrollTop = sc.scrollHeight;
        }
    }

    function updateLiveCopy(call) {
        const bodies = call.received.filter(m => !m.isError).map(m => m.message);
        lastResponseText = JSON.stringify(bodies.length === 1 && !call.mi.serverStream ? bodies[0] : bodies, null, 2);
        if (call.visible) {
            els.respCopy.hidden = bodies.length === 0;
        }
    }

    function onLiveEvent(call, ev) {
        switch (ev.type) {
            case "open":
                call.id = ev.id;
                break;
            case "headers":
                call.headers = ev.headers || [];
                if (call.visible) {
                    call.view.headersPanel.replaceChildren(kvTable(call.headers, "No response headers."));
                    call.view.headersCount.textContent = String(call.headers.length);
                }
                break;
            case "sent":
                while (call.sentCount < ev.sent) {
                    call.sentCount++;
                    const m = call.pending.shift();
                    appendLiveMessage(call, "sent", call.sentCount, ev.elapsedMS, codeBlock(m === undefined ? {} : m), false);
                }
                break;
            case "message":
                call.received.push({message: ev.message, isError: !!ev.isError});
                appendLiveMessage(call, "received", call.received.length, ev.elapsedMS,
                    messageBlock({message: ev.message, isError: !!ev.isError}, call.received.length - 1), !!ev.isError);
                updateLiveCopy(call);
                break;
            case "end":
                call.error = ev.error || null;
                call.trailers = ev.trailers || [];
                call.requests = ev.requests || null;
                endLiveCall(call);
                return;
            case "failure":
                endLiveCall(call, {message: ev.text || "The call failed."});
                return;
        }
        updateLiveStatus(call);
        updateInvokeButton();
    }

    function endLiveCall(call, failure) {
        if (call.ended) {
            return;
        }
        call.ended = true;
        call.failure = failure || null;
        call.durationMS = performance.now() - call.start;
        if (live === call) {
            live = null;
        }
        if (call.visible) {
            const v = call.view;
            v.controls.remove();
            v.trailersPanel.replaceChildren(kvTable(call.trailers || [], "No response trailers."));
            v.trailersCount.textContent = String((call.trailers || []).length);
            if (failure) {
                v.notices.appendChild(h("div", {class: "resp-section"}, alertBox("destructive", "The request didn't go through", failure.message)));
            }
            if (call.requests && call.requests.total !== call.requests.sent) {
                v.notices.appendChild(h("div", {class: "resp-section"}, alertBox("warning",
                    "Only " + call.requests.sent + " of " + call.requests.total + " request messages were accepted",
                    "The server ended the call before the client finished sending.")));
            }
            const err = call.error;
            if (err) {
                const box = alertBox("destructive", err.name + " (code " + err.code + ")", err.message !== err.name ? err.message : "");
                const details = err.details || [];
                if (details.length) {
                    const body = qs(".alert-body", box);
                    body.appendChild(h("div", {class: "alert-title", style: {marginTop: "6px"}, text: "Details"}));
                    details.forEach(d => body.appendChild(codeBlock(d.message)));
                }
                v.notices.appendChild(h("div", {class: "resp-section"}, box));
            }
            if (!failure && !err && call.received.length === 0) {
                v.timeline.appendChild(h("p", {class: "muted text-sm", text: "The server sent no response messages."}));
            }
            updateLiveStatus(call);
        }
        updateInvokeButton();

        const item = call.historyItem;
        item.request.data = JSON.parse(JSON.stringify(call.mi.clientStream ? call.sentAll : call.original));
        item.durationMS = call.durationMS;
        if (failure) {
            item.failureStatus = failure.status ? "HTTP " + failure.status : "network error";
        } else {
            item.responseData = historyResponseData({error: call.error, responses: call.received});
        }
        addHistory(item);
    }

    async function invokeLive(ctx) {
        const url = invokeURI + "/" + ctx.service + "." + ctx.method;
        const call = {
            url: url, mi: ctx.mi, id: null, visible: true,
            ended: false, halfClosed: !ctx.mi.clientStream, sending: false,
            pending: ctx.data.slice(), sentAll: ctx.data.slice(), original: ctx.original,
            sentCount: 0, received: [], headers: [], trailers: [],
            start: performance.now(), historyItem: ctx.historyItem,
            abort: new AbortController(), view: null,
        };
        live = call;
        buildLiveView(call);

        let resp;
        try {
            resp = await fetch(liveURL(call, "open"), {
                method: "POST",
                headers: requestHeaders(url, "POST", true),
                body: JSON.stringify({timeout_seconds: ctx.timeout, metadata: ctx.metadata, data: ctx.data}),
                credentials: "same-origin",
                signal: call.abort.signal,
            });
        } catch (e) {
            endLiveCall(call, call.cancelled
                ? {message: "The call was cancelled before it started."}
                : {message: "Couldn't reach the gRPC UI server. Check that it's still running.", status: 0});
            return;
        }
        if (!resp.ok) {
            const text = (await resp.text().catch(() => "")).trim();
            endLiveCall(call, {message: text || resp.statusText || ("HTTP " + resp.status), status: resp.status});
            return;
        }
        const reader = resp.body.getReader();
        const decoder = new TextDecoder();
        let buf = "";
        try {
            for (;;) {
                const {value, done} = await reader.read();
                if (done) {
                    break;
                }
                buf += decoder.decode(value, {stream: true});
                let nl;
                while ((nl = buf.indexOf("\n")) >= 0) {
                    const line = buf.slice(0, nl);
                    buf = buf.slice(nl + 1);
                    if (line.trim()) {
                        onLiveEvent(call, JSON.parse(line));
                    }
                }
            }
        } catch (e) {
            if (debug) {
                console.trace(e);
            }
            endLiveCall(call, {message: call.cancelled ? "The call was cancelled." : "Lost the connection to the gRPC UI server."});
            return;
        }
        endLiveCall(call, {message: "The call ended without a status from the server."});
    }

    async function liveOp(call, op, body) {
        return api(liveURL(call, op), {method: "POST", body: body || {}});
    }

    async function liveSend() {
        const call = live;
        if (!canSend(call) || !call.id || call.sending || !state.schemaReady) {
            return;
        }
        if (!onlyIfValid()) {
            return;
        }
        const req = state.request;
        const missing = new Set();
        const data = substitute(JSON.parse(JSON.stringify(Array.isArray(req) ? req : [req])), resolveVars(), missing);
        warnMissing(missing);
        if (data.length === 0) {
            toast("Nothing to send", {description: "Add a message to the request form first."});
            return;
        }
        call.sending = true;
        // queue them before asking, since "sent" events can arrive before
        // the send request returns
        call.pending.push(...data);
        call.sentAll.push(...data);
        updateInvokeButton();
        try {
            await liveOp(call, "send", {data: data});
        } catch (e) {
            call.pending.splice(call.pending.length - data.length, data.length);
            call.sentAll.splice(call.sentAll.length - data.length, data.length);
            toast("Couldn't send", {variant: "error", description: e.message});
        } finally {
            call.sending = false;
            updateInvokeButton();
        }
    }

    async function liveFinish() {
        const call = live;
        if (!canSend(call) || !call.id) {
            return;
        }
        call.halfClosed = true;
        updateInvokeButton();
        try {
            await liveOp(call, "close");
        } catch (e) {
            if (!call.ended) {
                toast("Couldn't finish sending", {variant: "error", description: e.message});
            }
        }
    }

    function liveCancel(call) {
        call = call || live;
        if (!call || call.ended) {
            return;
        }
        call.cancelled = true;
        if (call.visible && call.view) {
            call.view.hint.textContent = "Cancelling…";
            call.view.send.disabled = call.view.finish.disabled = call.view.cancel.disabled = true;
        }
        if (call.id) {
            liveOp(call, "cancel").catch(() => call.abort.abort());
        } else {
            call.abort.abort();
        }
    }

    // Cancels the live call, if any, and stops showing it.
    function stopLiveCall() {
        const call = live;
        if (!call) {
            return;
        }
        call.visible = false;
        live = null;
        liveCancel(call);
        updateInvokeButton();
    }

    els.invoke.addEventListener("click", () => invoke());
    els.fake.addEventListener("click", () => fillWithFakeData());

    // ---------------------------------------------------------------------
    // Storage
    //
    // History and saved requests are kept by grpcui's database when the page
    // has a storage API (cfg.storageURI, set by the standalone handler), and
    // in this browser's local storage otherwise. If the API can't be reached
    // at start up, the page falls back to local storage for the session.
    // ---------------------------------------------------------------------

    const storageURI = cfg.storageURI || "";
    let useRemote = !!storageURI;

    function storageAPI(path, opts) {
        return api(storageURI + path, opts);
    }

    function fallBackToLocal(e) {
        if (!useRemote) {
            return;
        }
        useRemote = false;
        if (debug) {
            console.warn("storage API unavailable", e);
        }
        toast("Couldn't reach grpcui's database", {
            variant: "error",
            description: "History and saved requests are kept in this browser for now." + (e && e.message ? "\n" + e.message : ""),
        });
    }

    // ---------------------------------------------------------------------
    // Drafts
    //
    // What was typed into a method's form (body, the request's own headers
    // and their inheritance switches) is kept per method and target, so it
    // comes back after switching methods or restarting grpcui. Drafts are
    // kept in grpcui's database, or in this browser without one. A form
    // that matches the method's defaults has no draft.
    // ---------------------------------------------------------------------

    const draftTarget = target || "-";
    const draftsLocalKey = `grpcui-drafts-${host}-${draftTarget}`;
    const drafts = new Map(); // "service.method" -> draft
    let draftsRemote = false;
    let draftTimer = null;
    let draftPending = null; // {service, method, draft} not saved yet
    let restoringDraft = false;
    let draftBadgeEl = null;

    const draftKey = (svc, method) => svc + "." + method;

    const draftsReady = (async () => {
        if (storageURI) {
            try {
                const res = await storageAPI("/drafts?target=" + encodeURIComponent(draftTarget));
                ((res && res.items) || []).forEach(d => drafts.set(draftKey(d.service, d.method), d.draft));
                draftsRemote = true;
                return;
            } catch (e) {
                if (debug) {
                    console.warn("couldn't load drafts from the database", e);
                }
            }
        }
        const local = storage.getJSON(draftsLocalKey, {});
        if (local && typeof local === "object") {
            Object.keys(local).forEach(k => drafts.set(k, local[k]));
        }
    })();

    function sameJSON(a, b) {
        return JSON.stringify(a === undefined ? null : a) === JSON.stringify(b === undefined ? null : b);
    }

    // The form as a draft, or null if it holds just the defaults.
    function currentDraft() {
        let data = state.request;
        try {
            // the JSON editor may be ahead of the form
            data = JSON.parse(els.raw.value);
        } catch (e) {
            // keep the form's value
        }
        const rows = state.requestRows
            .filter(r => (r.name && r.name.trim()) || (r.value && r.value.trim()))
            .map(r => {
                const out = {name: r.name || "", value: r.value || "", enabled: r.enabled !== false};
                if (r.fromScope) {
                    out.fromScope = true;
                }
                return out;
            });
        const draft = {
            data: JSON.parse(JSON.stringify(data === undefined ? null : data)),
            requestRows: rows,
            skipInherited: Array.from(state.skipInherited),
            inheritOff: !!state.inheritOff,
        };
        const isDefault = sameJSON(draft.data, state.defaultRequest) && !rows.length && !draft.skipInherited.length && !draft.inheritOff;
        return isDefault ? null : draft;
    }

    function persistDraft(service, method, draft, keepalive) {
        const k = draftKey(service, method);
        if (draft) {
            drafts.set(k, draft);
        } else {
            drafts.delete(k);
        }
        if (!draftsRemote) {
            const out = {};
            drafts.forEach((v, key) => out[key] = v);
            if (!storage.setJSON(draftsLocalKey, out) && debug) {
                console.warn("couldn't save drafts to local storage");
            }
            return;
        }
        const path = draft
            ? "/drafts"
            : "/drafts?target=" + encodeURIComponent(draftTarget) + "&service=" + encodeURIComponent(service) + "&method=" + encodeURIComponent(method);
        const body = draft ? {target: draftTarget, service: service, method: method, draft: draft} : undefined;
        if (keepalive) {
            // the page is going away: api() would be cut off
            const url = storageURI + path;
            try {
                fetch(url, {
                    method: draft ? "PUT" : "DELETE",
                    headers: requestHeaders(url, draft ? "PUT" : "DELETE", !!body),
                    body: body ? JSON.stringify(body) : undefined,
                    credentials: "same-origin",
                    keepalive: true,
                });
            } catch (e) {
                // nothing more to do while unloading
            }
            return;
        }
        storageAPI(path, {method: draft ? "PUT" : "DELETE", body: body}).catch(e => {
            if (debug) {
                console.warn("couldn't save the draft", e);
            }
        });
    }

    // Notes that the form changed; the draft is saved shortly after.
    function scheduleDraftSave() {
        if (restoringDraft || !state.schemaReady || !state.service) {
            return;
        }
        draftPending = {service: state.service, method: state.method, draft: currentDraft()};
        updateDraftBadge();
        clearTimeout(draftTimer);
        draftTimer = setTimeout(flushDraft, 400);
    }

    // Saves the pending draft now.
    function flushDraft(keepalive) {
        clearTimeout(draftTimer);
        draftTimer = null;
        const p = draftPending;
        draftPending = null;
        if (!p) {
            return;
        }
        const k = draftKey(p.service, p.method);
        if (sameJSON(drafts.get(k) || null, p.draft)) {
            return;
        }
        persistDraft(p.service, p.method, p.draft, keepalive === true);
    }

    window.addEventListener("pagehide", () => {
        // form fields apply their value when they lose focus
        const el = document.activeElement;
        if (el && el.closest && el.closest("#gu-req-body")) {
            el.blur();
        }
        flushDraft(true);
    });

    // Puts the selected method's draft, if any, into the freshly built form.
    function restoreDraft() {
        const d = drafts.get(draftKey(state.service, state.method));
        if (!d) {
            updateDraftBadge();
            return;
        }
        restoringDraft = true;
        try {
            state.requestRows = (Array.isArray(d.requestRows) ? d.requestRows : []).map(r => {
                const row = {name: r.name || "", value: r.value || "", enabled: r.enabled !== false};
                if (r.fromScope) {
                    row.fromScope = true;
                }
                return row;
            });
            state.skipInherited = new Set(Array.isArray(d.skipInherited) ? d.skipInherited : []);
            state.inheritOff = !!d.inheritOff;
            renderMetadataSection();
            if (!isUnset(d.data)) {
                updateJSONRequest(d.data);
                try {
                    validateJSON();
                } catch (e) {
                    // the schema changed since: keep the defaults
                    updateJSONRequest(state.request);
                    toast("Couldn't restore the draft of " + state.method, {variant: "error", description: e.message});
                }
            }
        } finally {
            restoringDraft = false;
        }
        updateDraftBadge();
    }

    function hasDraft() {
        if (!state.service) {
            return false;
        }
        if (draftPending && draftPending.service === state.service && draftPending.method === state.method) {
            return !!draftPending.draft;
        }
        return drafts.has(draftKey(state.service, state.method));
    }

    // The "Edited · Reset" badge in the method card.
    function draftBadge() {
        const reset = h("button", {type: "button", class: "btn btn-ghost btn-xs gu-draft-reset", "data-tooltip": "Forget the changes to this method's request and go back to the defaults"},
            icon("refresh", 12), "Reset");
        reset.addEventListener("click", async e => {
            e.preventDefault();
            e.stopPropagation();
            const ok = await confirmDialog({
                title: "Reset " + state.method + "?",
                description: "The request body and this request's own headers go back to the defaults. Saved requests and history are kept.",
                confirmLabel: "Reset",
                destructive: true,
            });
            if (ok) {
                resetToDefaults();
            }
        });
        draftBadgeEl = h("span", {class: "gu-draft"},
            h("span", {class: "badge badge-outline gu-draft-badge", "data-tooltip": "Your changes to this request are kept when you switch methods or restart grpcui", text: "Edited"}),
            reset);
        draftBadgeEl.hidden = !hasDraft();
        return draftBadgeEl;
    }

    function updateDraftBadge() {
        if (draftBadgeEl) {
            draftBadgeEl.hidden = !hasDraft();
        }
    }

    function resetToDefaults() {
        if (!state.service || !state.schemaReady) {
            return;
        }
        clearTimeout(draftTimer);
        draftPending = null;
        persistDraft(state.service, state.method, null);
        restoringDraft = true;
        try {
            state.requestRows = [];
            state.skipInherited = new Set();
            state.inheritOff = false;
            state.activeSaved = null;
            state.activeExample = -1;
            renderMetadataSection();
            updateJSONRequest(state.defaultRequest);
            validateJSON();
        } finally {
            restoringDraft = false;
        }
        updateDraftBadge();
        updateSavedButton();
    }

    // ---------------------------------------------------------------------
    // History
    // ---------------------------------------------------------------------

    const maxHistory = 100;
    const maxHistorySize = 1024 * 1024; // 1mb, for local storage
    let history = [];
    let historyReady = false;
    let historyView = null;

    function persistLocalHistory() {
        let data = JSON.stringify(history);
        while (data.length > maxHistorySize && history.length > 0) {
            // drop the oldest entries until it fits
            history = history.slice(0, -1);
            data = JSON.stringify(history);
        }
        if (!storage.set(KEYS.history, data) && debug) {
            console.warn("couldn't save history to local storage");
        }
    }

    function historyChanged() {
        if (historyView) {
            renderHistoryList();
        }
    }

    // Moves history kept in this browser by older versions into the database, once.
    async function migrateLocalHistory() {
        const flagKey = KEYS.history + "-migrated";
        if (storage.get(flagKey)) {
            return;
        }
        const local = storage.getJSON(KEYS.history, []);
        const items = (Array.isArray(local) ? local : [])
            .filter(it => it && typeof it.service === "string" && it.service && typeof it.method === "string" && it.method)
            .map(it => {
                const copy = Object.assign({}, it);
                delete copy.id;
                if (typeof copy.startTime !== "string") {
                    copy.startTime = new Date(0).toISOString();
                }
                return copy;
            });
        if (items.length) {
            await storageAPI("/history/import", {method: "POST", body: {target: target, items: items}});
        }
        storage.set(flagKey, "1");
    }

    async function loadHistory() {
        if (useRemote) {
            try {
                await migrateLocalHistory();
                const res = await storageAPI("/history?target=" + encodeURIComponent(target));
                history = (res && Array.isArray(res.items)) ? res.items : [];
                historyReady = true;
                historyChanged();
                return;
            } catch (e) {
                fallBackToLocal(e);
            }
        }
        const local = storage.getJSON(KEYS.history, []);
        history = Array.isArray(local) ? local : [];
        historyReady = true;
        historyChanged();
    }

    const byAssistant = item => item.source === "assistant";

    // What a history entry says about where a request was sent, and the
    // request before variables were filled in. An assistant may only be shown
    // the values in it if the user allowed that for this environment.
    function historyContext(request) {
        const env = activeEnv();
        return {
            template: JSON.parse(JSON.stringify(request === undefined ? null : request)),
            server: serverID,
            environmentId: env ? env.id : 0,
            environment: env ? env.name : "",
        };
    }

    // The calls of the user and of the assistant are counted separately.
    function trimHistory(items) {
        const count = {true: 0, false: 0};
        return items.filter(it => ++count[byAssistant(it)] <= maxHistory);
    }

    const historyPosts = new Set(); // entries that are being saved

    // Shows calls that were added or removed elsewhere, by the assistant or
    // in another page. Entries that are already shown stay the same objects.
    let historyRefresh = null;
    let historyRefreshAgain = false;
    function refreshHistory() {
        historyRefreshAgain = true;
        if (!historyRefresh) {
            historyRefresh = mergeHistory().catch(e => {
                if (debug) {
                    console.trace(e);
                }
            }).finally(() => {
                historyRefresh = null;
            });
        }
        return historyRefresh;
    }

    async function mergeHistory() {
        while (historyRefreshAgain && useRemote && historyReady) {
            historyRefreshAgain = false;
            // without their ids, own entries would show up twice
            await Promise.all(Array.from(historyPosts));
            const res = await storageAPI("/history?target=" + encodeURIComponent(target));
            if (historyPosts.size > 0) {
                historyRefreshAgain = true;
                continue;
            }
            const known = new Map(history.filter(it => !isUnset(it.id)).map(it => [it.id, it]));
            const unsaved = history.filter(it => isUnset(it.id));
            const items = ((res && res.items) || []).map(it => known.get(it.id) || it);
            const merged = unsaved.length === 0 ? items
                : unsaved.concat(items).sort((a, b) => Date.parse(b.startTime) - Date.parse(a.startTime));
            if (merged.length !== history.length || merged.some((it, i) => it !== history[i])) {
                history = merged;
                historyChanged();
            }
        }
    }

    function addHistory(item) {
        history = trimHistory([item].concat(history));
        if (useRemote) {
            const post = storageAPI("/history", {method: "POST", body: {target: target, item: item}})
                .then(res => {
                    if (res && !isUnset(res.id)) {
                        item.id = res.id;
                    }
                })
                .catch(e => toast("Couldn't save this call to history", {variant: "error", description: e.message}))
                .finally(() => historyPosts.delete(post));
            historyPosts.add(post);
        } else {
            persistLocalHistory();
        }
        historyChanged();
    }

    async function deleteHistoryItem(item) {
        if (useRemote) {
            if (isUnset(item.id)) {
                toast("That entry is still being saved. Try again in a moment.");
                return;
            }
            try {
                await storageAPI("/history/" + encodeURIComponent(item.id), {method: "DELETE"});
            } catch (e) {
                if (e.status === 404) {
                    // already gone (another tab, or trimmed): just drop it here
                    const gone = history.indexOf(item);
                    if (gone >= 0) {
                        history.splice(gone, 1);
                    }
                    historyChanged();
                    return;
                }
                toast("Couldn't delete that entry", {variant: "error", description: e.message});
                return;
            }
        }
        const i = history.indexOf(item);
        if (i >= 0) {
            history.splice(i, 1);
        }
        if (!useRemote) {
            persistLocalHistory();
        }
        historyChanged();
    }

    async function clearHistory() {
        if (useRemote) {
            try {
                await storageAPI("/history?target=" + encodeURIComponent(target), {method: "DELETE"});
            } catch (e) {
                toast("Couldn't clear history", {variant: "error", description: e.message});
                return;
            }
        }
        history = [];
        if (!useRemote) {
            persistLocalHistory();
        }
        historyChanged();
    }

    function download(filename, text) {
        const url = URL.createObjectURL(new Blob([text], {type: "application/json"}));
        const a = h("a", {href: url, download: filename, style: {display: "none"}});
        document.body.appendChild(a);
        a.click();
        a.remove();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
    }

    // Exports history in the same format as the -examples file.
    function exportHistory() {
        const out = history.map((entry, i) => {
            const item = Object.assign({}, entry);
            item.name = "Example #" + (i + 1) + " @ " + item.startTime;
            item.description = "";
            delete item.id;
            delete item.startTime;
            delete item.durationMS;
            delete item.responseData;
            delete item.failureStatus;
            ["ownMetadata", "source", "server", "template", "environment", "environmentId", "client", "approval"].forEach(k => delete item[k]);
            let req = item.request || {};
            if (Array.isArray(req.metadata)) {
                req = Object.assign({}, req, {metadata: req.metadata.filter(m => !m.hidden).map(m => ({name: m.name, value: m.value}))});
                item.request = req;
            }
            if (Object.prototype.hasOwnProperty.call(req, "timeout")) {
                // older entries stored a string 'timeout'
                req = Object.assign({}, req);
                const t = Number(req.timeout);
                req.timeout_seconds = req.timeout === "" || Number.isNaN(t) ? undefined : t;
                delete req.timeout;
                item.request = req;
            }
            return item;
        });
        download("history.json", JSON.stringify(out, null, 2));
    }

    function historyStatus(item) {
        if (item.failureStatus) {
            return h("span", {class: "badge badge-destructive", text: "Failed", "data-tooltip": item.failureStatus});
        }
        if (item.responseData && item.responseData.error) {
            return h("span", {class: "badge badge-destructive", text: item.responseData.error.name || "Error"});
        }
        return h("span", {class: "badge badge-success", text: "OK"});
    }

    function renderHistoryList() {
        const q = historyView.filter.value.trim().toLowerCase();
        const nodes = [];
        if (!historyReady) {
            nodes.push(h("div", {class: "gu-empty", "aria-busy": "true"}, icon("loader", 24, "spin")));
        } else if (history.length === 0) {
            nodes.push(h("div", {class: "gu-empty"}, icon("history", 28),
                h("p", {class: "gu-empty-title", text: "No requests yet"}),
                h("p", {class: "gu-empty-desc", text: "Requests you send show up here."})));
        } else {
            for (const item of history) {
                if (!q || (item.service + "/" + item.method).toLowerCase().includes(q)) {
                    nodes.push(historyRow(item));
                }
            }
            if (nodes.length === 0) {
                nodes.push(h("p", {class: "muted text-sm", style: {padding: "16px 20px"}, text: "No requests match “" + historyView.filter.value.trim() + "”."}));
            }
        }
        // Rows that stay are not taken out, so that they keep the focus and
        // stay open when the assistant's calls come in.
        const list = historyView.list;
        const keep = new Set(nodes);
        Array.from(list.children).forEach(el => {
            if (!keep.has(el)) {
                el.remove();
            }
        });
        const body = list.closest(".sheet-body");
        if (body) {
            body.style.overflowAnchor = "none"; // done below, for all browsers
        }
        const height = body ? body.scrollHeight : 0;
        nodes.forEach((el, i) => {
            if (list.children[i] !== el) {
                list.insertBefore(el, list.children[i] || null);
            }
        });
        if (body && body.scrollTop > 0 && historyView.query === q) {
            // new rows come in at the top: keep the others where they are
            body.scrollTop += Math.max(0, body.scrollHeight - height);
        }
        historyView.query = q;
    }

    function historyRow(item) {
        const valid = hasMethod(item.service, item.method);
        const cached = historyView.rows.get(item);
        if (cached && cached.valid === valid) {
            return cached.el;
        }
        const el = buildHistoryRow(item, valid);
        historyView.rows.set(item, {el: el, valid: valid});
        return el;
    }

    function buildHistoryRow(item, valid) {
        const full = item.service + "/" + item.method;
        const resp = item.responseData || {};
        const count = resp.responseMsgCount;
        const meta = [formatTime(item.startTime), formatDuration(item.durationMS || 0)];
        if (typeof count === "number" && count !== 1) {
            meta.push(plural(count, "message"));
        }
        if (resp.cutOff) {
            meta.push("cut off");
        }
        if (byAssistant(item) && item.environment) {
            meta.push(item.environment);
        }
        if (byAssistant(item) && item.flow) {
            meta.push("flow " + showHidden(item.flow));
        }
        const load = h("button", {type: "button", class: "btn btn-outline btn-xs", disabled: !valid}, "Load");
        const save = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Save as a saved request", "data-tooltip": "Save as a saved request"}, icon("bookmark", 14));
        const del = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Delete entry", "data-tooltip": "Delete"}, icon("trash", 14));
        const summary = h("summary", {class: "hist-summary"},
            icon("chevron-down", 14, "chevron"),
            historyStatus(item),
            h("div", {class: "hist-main"},
                h("div", {class: "hist-method mono" + (valid ? "" : " invalid"), text: splitService(item.service).name + "/" + item.method, title: valid ? full : full + " (no longer available)"}),
                h("div", {class: "hist-meta"},
                    byAssistant(item) ? h("span", {class: "badge badge-secondary hist-by", "data-tooltip": "Called by " + (showHidden(item.client || "") || "an assistant") + " through MCP"}, icon("bot", 11), "Assistant") : null,
                    meta.filter(Boolean).join(" · "))),
            h("div", {class: "hist-actions"}, load, save, del));
        const details = h("details", {class: "hist-item"}, summary);
        details.addEventListener("toggle", () => {
            if (details.open && !details._built) {
                details._built = true;
                const req = item.request || {};
                const t = !isUnset(req.timeout_seconds) ? req.timeout_seconds : req.timeout;
                const clean = byAssistant(item) ? showHidden : v => v;
                const metadata = (req.metadata || []).map(m => ({name: clean(m.name), value: m.hidden ? "Hidden, from " + scopeName(m.from) : clean(m.value)}));
                details.appendChild(h("div", {class: "hist-detail"},
                    h("div", {class: "md-title", text: "Request"}),
                    codeBlock(byAssistant(item) ? showHidden(JSON.stringify(req.data, null, 2)) : req.data),
                    h("div", {class: "md-title", text: "Metadata"}),
                    kvTable(metadata, "No metadata."),
                    !isUnset(t) && t !== "" ? h("div", {class: "muted text-sm", text: "Timeout: " + t + " s"}) : null,
                    byAssistant(item) && assistantURI ? assistantAnswer(item) : null));
            }
        });
        load.addEventListener("click", e => {
            e.preventDefault();
            e.stopPropagation();
            closeSheet();
            loadHistoryItem(item);
        });
        save.addEventListener("click", e => {
            e.preventDefault();
            e.stopPropagation();
            const req = Object.assign({}, item.request, {metadata: Array.isArray(item.ownMetadata) ? item.ownMetadata : []});
            openSaveDialog(normalizeSaved({service: item.service, method: item.method, request: req}));
        });
        del.addEventListener("click", e => {
            e.preventDefault();
            e.stopPropagation();
            deleteHistoryItem(item);
        });
        return details;
    }

    // Loads a history entry into the form. The assistant's entries don't have
    // the values of headers that hold a credential, so those are taken from
    // the scopes, which is where they came from.
    async function loadHistoryItem(item) {
        const metadata = (item.request && item.request.metadata) || [];
        if (!metadata.some(m => m.hidden)) {
            loadRequest(item, {fromHistory: true});
            return;
        }
        if (await settingsForSending(true)) {
            toast("Couldn't load that request", {variant: "error", description: "Its headers come from grpcui's database, which couldn't be read."});
            return;
        }
        const scopes = resolveMetadata(chainFor(item.service, item.method));
        const done = new Set();
        const gone = [];
        const rows = [];
        for (const m of metadata) {
            const key = (m.name || "").toLowerCase();
            if (!m.hidden) {
                rows.push(m);
            } else if (!done.has(key)) {
                done.add(key);
                const now = scopes.get(key);
                if (now) {
                    now.values.forEach(v => rows.push({name: now.name, value: v, from: now.source}));
                } else {
                    gone.push(m.name);
                }
            }
        }
        loadRequest(Object.assign({}, item, {request: Object.assign({}, item.request, {metadata: rows})}), {fromHistory: true});
        if (gone.length) {
            toast(gone.join(", ") + (gone.length > 1 ? " aren't set any more" : " isn't set any more"), {description: "It was left out of the request."});
        }
    }

    function openHistory() {
        const filter = h("input", {type: "search", class: "input input-sm", placeholder: "Filter by method", "aria-label": "Filter history", autocomplete: "off"});
        const list = h("div", {class: "hist-list"});
        const exportBtn = h("button", {type: "button", class: "btn btn-outline btn-sm"}, icon("download", 14), "Export");
        const clearBtn = h("button", {type: "button", class: "btn btn-ghost btn-sm text-destructive"}, icon("trash", 14), "Clear history");
        openSheet({
            title: "History",
            description: "The last " + maxHistory + " calls to this server" + (assistantURI ? ", and the last " + maxHistory + " of the assistant, " : ", ") + (useRemote ? "kept in grpcui's database on this computer." : "kept in this browser."),
            body: [h("div", {class: "hist-filter"}, filter), list],
            footer: [clearBtn, h("div", {class: "gu-spacer"}), exportBtn],
            onClose: () => {
                historyView = null;
            },
            initialFocus: filter,
        });
        historyView = {filter: filter, list: list, query: "", rows: new Map()};
        filter.addEventListener("input", renderHistoryList);
        exportBtn.addEventListener("click", exportHistory);
        clearBtn.addEventListener("click", async () => {
            const ok = await confirmDialog({
                title: "Clear history?",
                description: "This deletes every call to this server from history. Saved requests aren't affected. You can't undo this.",
                confirmLabel: "Clear history",
                destructive: true,
            });
            if (ok) {
                clearHistory();
            }
        });
        renderHistoryList();
    }

    qs("#gu-history-btn").addEventListener("click", openHistory);

    // Loads a history entry, example or saved request into the form.
    function loadRequest(item, opts) {
        opts = opts || {};
        const req = item.request || {};
        if (!hasMethod(item.service, item.method)) {
            toast("That method isn't available on this server", {variant: "error", description: item.service + "/" + item.method});
            return;
        }
        // older versions stored 'timeout'; examples and saved requests use 'timeout_secs'
        let t = req.timeout_seconds;
        if (isUnset(t)) {
            t = req.timeout_secs;
        }
        if (isUnset(t)) {
            t = req.timeout;
        }
        els.timeout.value = isUnset(t) ? "" : String(t);
        markValid(els.timeout);

        // A history replay restores every header that was sent. Mark the ones
        // that weren't the request's own (older entries didn't record that, so
        // all of theirs), so saving the request later doesn't capture them.
        const own = opts.fromHistory ? (Array.isArray(item.ownMetadata) ? item.ownMetadata : []) : null;
        const isOwn = m => m.from ? m.from === "assistant" : !own || own.some(o => o.name === m.name && o.value === m.value);
        state.requestRows = (req.metadata || []).map(m => {
            const row = {name: m.name || "", value: m.value || "", enabled: true};
            if (!isOwn(m)) {
                row.fromScope = true;
            }
            return row;
        });
        state.skipInherited = new Set();
        state.inheritOff = !!opts.fromHistory;
        validation = null;
        reqTabs.select("form", true);

        selectMethod(item.service, item.method, {
            fromLoad: true,
            onReady: () => {
                if (isUnset(req.data)) {
                    return;
                }
                updateJSONRequest(req.data);
                try {
                    validateJSON();
                } catch (e) {
                    markInvalid(els.raw, e.message);
                    reqTabs.select("json", true);
                    toast("Couldn't load that request into the form", {variant: "error", description: e.message});
                }
            },
        });
        state.activeExample = isUnset(opts.exampleIndex) ? -1 : opts.exampleIndex;
        state.activeSaved = isUnset(opts.savedId) ? null : opts.savedId;
    }

    // ---------------------------------------------------------------------
    // Saved requests
    //
    // Named request bodies (plus timeout and the request's own headers) for
    // a method, meant for sharing. The export file uses the same format as
    // the -examples flag, so a shared file also works as grpcui -examples.
    // ---------------------------------------------------------------------

    const savedLocalKey = `grpcui-saved-${host}`;
    let savedItems = [];
    let savedReady = false;
    let savedView = null;
    let examples = [];

    // JSON with object keys sorted, for spotting duplicates (matches the
    // server, which re-encodes through a Go map).
    function canonicalJSON(v) {
        if (Array.isArray(v)) {
            return "[" + v.map(canonicalJSON).join(",") + "]";
        }
        if (v && typeof v === "object") {
            return "{" + Object.keys(v).sort().map(k => JSON.stringify(k) + ":" + canonicalJSON(v[k])).join(",") + "}";
        }
        const s = JSON.stringify(v);
        return s === undefined ? "null" : s;
    }

    // Accepts a saved request, an -examples entry or a history entry and
    // returns {name, description, service, method, request:{timeout_secs?, metadata?, data}}.
    function normalizeSaved(raw) {
        raw = raw || {};
        const req = raw.request || {};
        let t = req.timeout_secs;
        if (isUnset(t)) {
            t = req.timeout_seconds;
        }
        if (isUnset(t) && !isUnset(req.timeout) && req.timeout !== "") {
            t = Number(req.timeout);
        }
        const out = {
            name: String(isUnset(raw.name) ? "" : raw.name).trim(),
            description: String(isUnset(raw.description) ? "" : raw.description).trim(),
            service: String(isUnset(raw.service) ? "" : raw.service).trim(),
            method: String(isUnset(raw.method) ? "" : raw.method).trim(),
            request: {},
        };
        if (typeof t === "number" && isFinite(t) && t > 0) {
            out.request.timeout_secs = t;
        }
        const md = (Array.isArray(req.metadata) ? req.metadata : [])
            .filter(m => m && !isUnset(m.name) && String(m.name).trim())
            .map(m => ({name: String(m.name).trim(), value: isUnset(m.value) ? "" : String(m.value)}));
        if (md.length) {
            out.request.metadata = md;
        }
        out.request.data = req.data;
        return out;
    }

    function checkSaved(item, where) {
        const prefix = where ? where + ": " : "";
        if (!item.service || !item.method) {
            throw new Error(prefix + "it needs a service and a method.");
        }
        if (!item.name) {
            throw new Error(prefix + "it needs a name.");
        }
        if (isUnset(item.request.data)) {
            throw new Error(prefix + "it has no request data.");
        }
    }

    function savedKey(item) {
        return [item.service, item.method, item.name, canonicalJSON(item.request)].join("\u0000");
    }

    function localSaved() {
        const v = storage.getJSON(savedLocalKey, []);
        return Array.isArray(v) ? v : [];
    }

    function writeLocalSaved(items) {
        if (!storage.setJSON(savedLocalKey, items)) {
            throw new Error("This browser's storage is full or turned off.");
        }
    }

    // Same promise-based interface for the database and local storage.
    const savedStore = {
        async list() {
            if (useRemote) {
                const res = await storageAPI("/saved");
                return (res && Array.isArray(res.items)) ? res.items : [];
            }
            return localSaved();
        },
        async create(item) {
            checkSaved(item);
            if (useRemote) {
                return storageAPI("/saved", {method: "POST", body: item});
            }
            const items = localSaved();
            const now = new Date().toISOString();
            const stored = Object.assign({}, item, {id: items.reduce((m, x) => Math.max(m, x.id || 0), 0) + 1, createdAt: now, updatedAt: now});
            items.push(stored);
            writeLocalSaved(items);
            return stored;
        },
        async update(id, item) {
            checkSaved(item);
            if (useRemote) {
                return storageAPI("/saved/" + encodeURIComponent(id), {method: "PUT", body: item});
            }
            const items = localSaved();
            const i = items.findIndex(x => x.id === id);
            if (i < 0) {
                throw new Error("That saved request no longer exists.");
            }
            items[i] = Object.assign({}, item, {id: id, createdAt: items[i].createdAt, updatedAt: new Date().toISOString()});
            writeLocalSaved(items);
            return items[i];
        },
        async remove(id) {
            if (useRemote) {
                try {
                    await storageAPI("/saved/" + encodeURIComponent(id), {method: "DELETE"});
                } catch (e) {
                    if (e.status !== 404) {
                        throw e; // 404: already deleted, e.g. in another tab
                    }
                }
                return;
            }
            writeLocalSaved(localSaved().filter(x => x.id !== id));
        },
        async importItems(items) {
            items.forEach((it, i) => checkSaved(it, "Item " + (i + 1)));
            if (useRemote) {
                return storageAPI("/saved/import", {method: "POST", body: {items: items}});
            }
            const existing = localSaved();
            // also count "name (2)" copies from earlier imports as duplicates,
            // so importing the same file again adds nothing (like the server)
            const seen = new Set();
            for (const x of existing) {
                const n = normalizeSaved(x);
                seen.add(savedKey(n));
                const m = /^(.*) \((\d+)\)$/.exec(n.name);
                if (m && Number(m[2]) >= 2) {
                    seen.add(savedKey(Object.assign({}, n, {name: m[1]})));
                }
            }
            let nextId = existing.reduce((m, x) => Math.max(m, x.id || 0), 0) + 1;
            const now = new Date().toISOString();
            let imported = 0;
            let skipped = 0;
            let renamed = 0;
            const taken = new Set(existing.map(x => [x.service, x.method, x.name].join("\u0000")));
            for (const it of items) {
                const key = savedKey(it);
                if (seen.has(key)) {
                    skipped++;
                    continue;
                }
                seen.add(key);
                // same name, different request: keep both, as "name (2)", ...
                let name = it.name;
                const nameKey = n => [it.service, it.method, n].join("\u0000");
                if (taken.has(nameKey(name))) {
                    let n = 2;
                    while (taken.has(nameKey(it.name + " (" + n + ")"))) {
                        n++;
                    }
                    name = it.name + " (" + n + ")";
                    renamed++;
                }
                taken.add(nameKey(name));
                existing.push(Object.assign({}, it, {name: name, id: nextId++, createdAt: now, updatedAt: now}));
                imported++;
            }
            writeLocalSaved(existing);
            return {imported: imported, skipped: skipped, renamed: renamed};
        },
    };

    function compareSaved(a, b) {
        return a.service.localeCompare(b.service) || a.method.localeCompare(b.method) ||
            a.name.localeCompare(b.name) || ((a.id || 0) - (b.id || 0));
    }

    // Moves saved requests kept in this browser (before a database was in
    // use) into the database, once. Exact duplicates are skipped by the server.
    async function migrateLocalSaved() {
        const flagKey = savedLocalKey + "-migrated";
        if (!useRemote || storage.get(flagKey)) {
            return;
        }
        const items = localSaved().map(normalizeSaved).filter(it => {
            try {
                checkSaved(it);
                return true;
            } catch (e) {
                return false;
            }
        });
        if (items.length) {
            await storageAPI("/saved/import", {method: "POST", body: {items: items}});
        }
        storage.set(flagKey, "1");
    }

    async function reloadSaved() {
        try {
            if (!savedReady) {
                await migrateLocalSaved();
            }
            savedItems = (await savedStore.list()).slice().sort(compareSaved);
        } catch (e) {
            if (!savedReady) {
                // first load: use this browser's copy (fallBackToLocal is a
                // no-op if history already switched to local mode)
                fallBackToLocal(e);
                savedItems = localSaved().slice().sort(compareSaved);
            } else {
                toast("Couldn't load saved requests", {variant: "error", description: e.message});
            }
        }
        savedReady = true;
        if (savedView) {
            const ids = new Set(savedItems.map(s => s.id));
            savedView.selected = new Set(Array.from(savedView.selected).filter(id => ids.has(id)));
            renderSavedList();
        }
        updateSavedButton();
    }

    // ----- Saved menu in the request header -----

    const savedBtn = qs("#gu-saved-btn");
    const savedCount = qs("#gu-saved-count");

    function savedForCurrent() {
        return savedItems.filter(s => s.service === state.service && s.method === state.method);
    }

    function updateSavedButton() {
        if (!savedCount) {
            return;
        }
        const n = savedForCurrent().length;
        savedCount.textContent = String(n);
        savedCount.hidden = n === 0;
        savedBtn.setAttribute("aria-label", "Saved requests" + (n ? " (" + n + " for this method)" : ""));
    }

    // The request as it is now: body, timeout and the request's own headers
    // (inherited metadata is not included).
    function currentRequestSnapshot() {
        const request = {data: JSON.parse(JSON.stringify(state.request === undefined ? null : state.request))};
        const t = parseTimeout();
        if (t) {
            request.timeout_secs = t;
        }
        const md = ownRequestHeaders();
        if (md.length) {
            request.metadata = md;
        }
        const out = {service: state.service, method: state.method, request: request, fromCurrent: true};
        const active = savedItems.find(s => s.id === state.activeSaved && s.service === state.service && s.method === state.method);
        if (active) {
            out.defaultName = active.name;
            out.defaultDescription = active.description || "";
        }
        return out;
    }

    function saveCurrentRequest() {
        if (!state.service || !state.schemaReady) {
            return;
        }
        if (!onlyIfValid()) {
            return;
        }
        openSaveDialog(currentRequestSnapshot());
    }

    function openSaveDialog(src) {
        const nameF = dialogField("Name", {placeholder: "Valid order with two items"});
        const descF = dialogField("Description", {placeholder: "Optional", multiline: true});
        const mdCount = (src.request.metadata || []).length;
        const parts = ["the request body"];
        if (src.request.timeout_secs) {
            parts.push("timeout");
        }
        if (mdCount) {
            parts.push(plural(mdCount, "header") + " set on this request");
        }
        const what = parts.length > 1 ? parts.slice(0, -1).join(", ") + " and " + parts[parts.length - 1] : parts[0];
        const info = h("p", {class: "dlg-hint"}, "Saves " + what + " for ", h("span", {class: "mono", text: splitService(src.service).name + "/" + src.method}), ". Inherited metadata isn't included.");
        const replaceHint = h("p", {class: "dlg-hint dlg-warn", text: "A saved request with this name already exists for this method. Saving replaces it."});
        replaceHint.hidden = true;
        let submitBtn = null;
        const existingFor = name => savedItems.find(s => s.service === src.service && s.method === src.method && s.name === name.trim());
        const sync = () => {
            const ex = existingFor(nameF.input.value);
            replaceHint.hidden = !ex;
            if (submitBtn) {
                submitBtn.textContent = ex ? "Replace" : "Save";
            }
        };
        nameF.input.addEventListener("input", sync);
        if (src.defaultName) {
            nameF.input.value = src.defaultName;
            descF.input.value = src.defaultDescription || "";
        }
        openFormDialog({
            title: "Save request",
            body: [nameF.el, descF.el, info, replaceHint],
            submitLabel: "Save",
            onReady: r => {
                submitBtn = r.submit;
                sync();
                nameF.input.select();
            },
            onSubmit: async () => {
                const name = nameF.input.value.trim();
                if (!name) {
                    nameF.input.focus();
                    throw new Error("Enter a name.");
                }
                const item = {name: name, description: descF.input.value.trim(), service: src.service, method: src.method, request: src.request};
                const ex = existingFor(name);
                let stored;
                try {
                    stored = ex ? await savedStore.update(ex.id, item) : await savedStore.create(item);
                } catch (e) {
                    if (!ex || e.status !== 404) {
                        throw e;
                    }
                    stored = await savedStore.create(item); // it was deleted elsewhere
                }
                await reloadSaved();
                if (src.fromCurrent && stored && !isUnset(stored.id)) {
                    state.activeSaved = stored.id;
                }
                toast(ex ? "Saved request replaced" : "Request saved", {variant: "success", description: name});
            },
        });
    }

    savedBtn.addEventListener("click", () => {
        const items = [];
        const mine = savedForCurrent();
        if (mine.length) {
            items.push({heading: "Saved for " + (state.method || "this method")});
            mine.forEach(s => items.push({
                label: s.name,
                description: s.description,
                checked: s.id === state.activeSaved,
                onSelect: () => loadRequest(s, {savedId: s.id}),
            }));
        }
        if (examples.length) {
            const ordered = examples.map((ex, i) => ({ex: ex, i: i}))
                .sort((a, b) => Number(b.ex.service === state.service && b.ex.method === state.method) - Number(a.ex.service === state.service && a.ex.method === state.method));
            items.push({heading: "Examples"});
            ordered.forEach(x => items.push({
                label: x.ex.name || ("Example " + (x.i + 1)),
                description: x.ex.description || (x.ex.service + "/" + x.ex.method),
                checked: x.i === state.activeExample,
                onSelect: () => loadRequest(x.ex, {exampleIndex: x.i}),
            }));
        }
        if (!mine.length && !examples.length) {
            items.push({heading: savedReady ? "Nothing saved for this method yet" : "Loading…"});
        }
        items.push({separator: true});
        items.push({label: "Save current request…", icon: "plus", description: IS_MAC ? "⌘S" : "Ctrl S", onSelect: saveCurrentRequest});
        items.push({label: "Manage saved requests…", icon: "bookmark", onSelect: openSavedSheet});
        openMenu(savedBtn, items, {align: "end"});
    });

    // ----- Saved requests panel -----

    function openSavedSheet() {
        const filter = h("input", {type: "search", class: "input input-sm", placeholder: "Filter by name, service or method", "aria-label": "Filter saved requests", autocomplete: "off"});
        const selectAll = h("input", {type: "checkbox", class: "checkbox", "aria-label": "Select all shown"});
        const list = h("div", {class: "saved-list"});
        const selCount = h("span", {class: "muted text-sm"});
        const fileInput = h("input", {type: "file", accept: "application/json,.json", class: "sr-only", tabindex: "-1", "aria-hidden": "true"});
        const importBtn = h("button", {type: "button", class: "btn btn-outline btn-sm"}, icon("upload", 14), "Import");
        const exportBtn = h("button", {type: "button", class: "btn btn-primary btn-sm"}, icon("download", 14), "Export…");
        openSheet({
            title: "Saved requests",
            description: (useRemote ? "Kept in grpcui's database on this computer." : "Kept in this browser.") +
                " Export them to share with other people, or import a file someone shared with you.",
            body: [h("div", {class: "saved-toolbar"}, h("label", {class: "saved-check", "data-tooltip": "Select all shown"}, selectAll), filter), list, fileInput],
            footer: [selCount, h("div", {class: "gu-spacer"}), importBtn, exportBtn],
            onClose: () => {
                savedView = null;
            },
            initialFocus: filter,
        });
        savedView = {filter: filter, list: list, selectAll: selectAll, selCount: selCount, exportBtn: exportBtn, selected: new Set()};
        filter.addEventListener("input", renderSavedList);
        selectAll.addEventListener("change", () => {
            const shown = visibleSaved();
            shown.forEach(s => selectAll.checked ? savedView.selected.add(s.id) : savedView.selected.delete(s.id));
            renderSavedList();
        });
        importBtn.addEventListener("click", () => fileInput.click());
        fileInput.addEventListener("change", () => {
            const file = fileInput.files && fileInput.files[0];
            fileInput.value = "";
            if (file) {
                importSavedFile(file);
            }
        });
        exportBtn.addEventListener("click", () => openExportDialog({saved: true}));
        renderSavedList();
    }

    function visibleSaved() {
        const q = savedView.filter.value.trim().toLowerCase();
        if (!q) {
            return savedItems;
        }
        return savedItems.filter(s => [s.name, s.description || "", s.service, s.method, s.service + "/" + s.method]
            .some(v => v.toLowerCase().includes(q)));
    }

    // Sets a group checkbox to checked / unchecked / mixed for the given ids.
    function setGroupCheck(box, ids) {
        const n = ids.filter(id => savedView.selected.has(id)).length;
        box.checked = n > 0 && n === ids.length;
        box.indeterminate = n > 0 && n < ids.length;
    }

    function groupCheckbox(ids, label) {
        const box = h("input", {type: "checkbox", class: "checkbox", "aria-label": "Select " + label});
        setGroupCheck(box, ids);
        box.addEventListener("change", () => {
            ids.forEach(id => box.checked ? savedView.selected.add(id) : savedView.selected.delete(id));
            renderSavedList();
        });
        return box;
    }

    function renderSavedList() {
        const v = savedView;
        const list = v.list;
        list.replaceChildren();
        const total = savedItems.length;
        const nSel = v.selected.size;
        v.selCount.textContent = total ? (nSel ? nSel + " of " + total + " selected" : plural(total, "saved request")) : "";
        v.exportBtn.disabled = total === 0;
        if (!savedReady) {
            list.appendChild(h("div", {class: "gu-empty", "aria-busy": "true"}, icon("loader", 24, "spin")));
            return;
        }
        if (total === 0) {
            list.appendChild(h("div", {class: "gu-empty"}, icon("bookmark", 28),
                h("p", {class: "gu-empty-title", text: "No saved requests yet"}),
                h("p", {class: "gu-empty-desc", text: "Use Saved › Save current request, or import a file someone shared with you."})));
            setGroupCheck(v.selectAll, []);
            return;
        }
        const shown = visibleSaved();
        setGroupCheck(v.selectAll, shown.map(s => s.id));
        if (shown.length === 0) {
            list.appendChild(h("p", {class: "muted text-sm", style: {padding: "12px 0"}, text: "Nothing matches “" + v.filter.value.trim() + "”."}));
            return;
        }
        // group: service -> method -> items (savedItems is already sorted)
        const bySvc = new Map();
        for (const s of shown) {
            if (!bySvc.has(s.service)) {
                bySvc.set(s.service, new Map());
            }
            const byMethod = bySvc.get(s.service);
            if (!byMethod.has(s.method)) {
                byMethod.set(s.method, []);
            }
            byMethod.get(s.method).push(s);
        }
        for (const [svc, byMethod] of bySvc) {
            const svcIds = Array.from(byMethod.values()).flat().map(s => s.id);
            const group = h("section", {class: "saved-svc"},
                h("div", {class: "saved-svc-head"},
                    h("label", {class: "saved-check"}, groupCheckbox(svcIds, "all of " + svc)),
                    icon("server", 14, "muted"),
                    h("span", {class: "mono saved-svc-name", text: svc, title: svc})));
            for (const [method, items] of byMethod) {
                const available = hasMethod(svc, method);
                group.appendChild(h("div", {class: "saved-method-head"},
                    h("label", {class: "saved-check"}, groupCheckbox(items.map(s => s.id), "all of " + method)),
                    h("span", {class: "mono", text: method}),
                    available ? null : h("span", {class: "badge badge-outline", "data-tooltip": "This server doesn't have this method, so these can't be loaded here.", text: "not on this server"})));
                for (const s of items) {
                    group.appendChild(savedRow(s, available));
                }
            }
            list.appendChild(group);
        }
    }

    function savedRow(s, available) {
        const box = h("input", {type: "checkbox", class: "checkbox", checked: savedView.selected.has(s.id), "aria-label": "Select " + s.name});
        box.addEventListener("change", () => {
            if (box.checked) {
                savedView.selected.add(s.id);
            } else {
                savedView.selected.delete(s.id);
            }
            renderSavedList();
        });
        const load = h("button", {type: "button", class: "btn btn-outline btn-xs", disabled: !available}, "Load");
        const edit = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Rename " + s.name, "data-tooltip": "Rename or describe"}, icon("pencil", 13));
        const del = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Delete " + s.name, "data-tooltip": "Delete"}, icon("trash", 14));
        load.addEventListener("click", () => {
            closeSheet();
            loadRequest(s, {savedId: s.id});
        });
        edit.addEventListener("click", () => openEditSavedDialog(s));
        del.addEventListener("click", async () => {
            const ok = await confirmDialog({
                title: "Delete “" + s.name + "”?",
                description: "This removes the saved request for " + s.method + ". You can't undo this.",
                confirmLabel: "Delete",
                destructive: true,
            });
            if (!ok) {
                return;
            }
            try {
                await savedStore.remove(s.id);
                if (state.activeSaved === s.id) {
                    state.activeSaved = null;
                }
                await reloadSaved();
            } catch (e) {
                toast("Couldn't delete that saved request", {variant: "error", description: e.message});
            }
        });
        const meta = [];
        const req = s.request || {};
        if (req.metadata && req.metadata.length) {
            meta.push(plural(req.metadata.length, "header"));
        }
        if (req.timeout_secs) {
            meta.push(req.timeout_secs + " s timeout");
        }
        return h("div", {class: "saved-item" + (s.id === state.activeSaved ? " active" : "")},
            h("label", {class: "saved-check"}, box),
            h("div", {class: "saved-main"},
                h("div", {class: "saved-name", text: s.name}),
                s.description ? h("div", {class: "saved-desc", text: s.description}) : null,
                meta.length ? h("div", {class: "saved-meta", text: meta.join(" · ")}) : null),
            h("div", {class: "hist-actions"}, load, edit, del));
    }

    function openEditSavedDialog(s) {
        const nameF = dialogField("Name", {value: s.name});
        const descF = dialogField("Description", {value: s.description || "", placeholder: "Optional", multiline: true});
        openFormDialog({
            title: "Edit saved request",
            body: [nameF.el, descF.el, h("p", {class: "dlg-hint"}, "To change the request itself, load it, edit it and save it again under the same name.")],
            submitLabel: "Save",
            onSubmit: async () => {
                const name = nameF.input.value.trim();
                if (!name) {
                    throw new Error("Enter a name.");
                }
                const clash = savedItems.find(x => x.id !== s.id && x.service === s.service && x.method === s.method && x.name === name);
                if (clash) {
                    throw new Error("Another saved request for " + s.method + " already has that name.");
                }
                await savedStore.update(s.id, normalizeSaved(Object.assign({}, s, {name: name, description: descF.input.value.trim()})));
                await reloadSaved();
            },
        });
    }

    // Shape written to export files: the -examples format.
    function exportShape(s, includeMetadata) {
        const req = s.request || {};
        const out = {name: s.name};
        if (s.description) {
            out.description = s.description;
        }
        out.service = s.service;
        out.method = s.method;
        out.request = {};
        if (!isUnset(req.timeout_secs)) {
            out.request.timeout_secs = req.timeout_secs;
        }
        if (includeMetadata && Array.isArray(req.metadata) && req.metadata.length) {
            out.request.metadata = req.metadata;
        }
        out.request.data = req.data;
        return out;
    }

    // A copy of a passkey flow's definition for export files, without the
    // headers of its RPCs unless asked.
    function exportPasskeyFlow(f, includeMetadata) {
        const flow = JSON.parse(JSON.stringify(f.flow || {}));
        if (!includeMetadata) {
            ["begin", "finish"].forEach(k => {
                if (flow[k] && flow[k].request) {
                    delete flow[k].request.metadata;
                }
            });
        }
        return {name: f.name, kind: f.kind, flow: flow};
    }

    // A copy of an RPC flow for export files. Passkey steps name their
    // passkey flow, since ids differ between databases.
    function exportRpcFlow(f, includeMetadata) {
        const flow = JSON.parse(JSON.stringify(f.flow || {}));
        (flow.steps || []).forEach(st => {
            if (st.type === "passkey") {
                const pf = passkeyFlowFor(st);
                if (pf) {
                    st.passkeyFlow = pf.name;
                }
                delete st.passkeyFlowId;
            }
            if (!includeMetadata && st.request) {
                delete st.request.metadata;
            }
            if (st.type === "upload" && !includeMetadata) {
                (st.headers || []).forEach(m => {
                    if (CREDENTIAL_RE.test(m.name || "") && !/^((bearer|basic)\s+)?\{\{[^}]*\}\}$/i.test((m.value || "").trim())) {
                        m.value = "";
                    }
                });
                st.url = hideQuery(st.url || "");
            }
        });
        return {name: f.name, flow: flow};
    }

    function exportEnvironment(e, includeSecrets) {
        const out = {name: e.global ? "Globals" : e.name, vars: (e.vars || []).map(v => {
            const o = {name: v.name, value: v.value || "", enabled: v.enabled !== false};
            if (v.secret) {
                o.secret = true;
                if (!includeSecrets) {
                    o.value = "";
                }
            }
            return o;
        })};
        if (e.global) {
            out.global = true;
        }
        return out;
    }

    // Exports saved requests, passkey flows, RPC flows and variables.
    // preset says which start ticked. With only saved requests ticked, the
    // file is a plain list in the -examples format.
    function openExportDialog(preset) {
        preset = preset && !(preset instanceof Event) ? preset : {saved: true};
        const selected = savedView ? savedItems.filter(s => savedView.selected.has(s.id)) : [];
        const savedList = selected.length ? selected : savedItems;
        const envList = environments.filter(e => !e.global || (e.vars || []).length);
        const pkList = passkeysAvailable() ? flows : [];
        const section = (label, count, checked, hint) => {
            const cb = h("input", {type: "checkbox", class: "checkbox", checked: !!checked && count > 0, disabled: count === 0});
            const el = h("label", {class: "dlg-choice" + (count ? "" : " disabled")}, cb,
                h("span", null, label + " ", h("span", {class: "muted", text: "(" + count + ")"}),
                    hint ? h("span", {class: "dlg-hint", text: hint}) : null));
            return {cb: cb, el: el};
        };
        const savedS = section("Saved requests", savedList.length, preset.saved, selected.length ? "Only the ones selected in the list." : "");
        const pkS = section("Passkey flows", pkList.length, preset.passkeyFlows, "The flows only. Passkeys and their keys stay in grpcui's database.");
        const rpcS = section("Flows", rpcFlows.length, preset.rpcFlows, "Passkey flows they run are included too.");
        const envS = section("Variables and environments", envList.length, preset.environments, "");
        const mdSwitch = h("input", {type: "checkbox", class: "switch", "aria-label": "Include metadata and secret values"});
        openFormDialog({
            title: "Export",
            description: "Downloads a JSON file you can share. Others can import it into grpcui. A file with only saved requests also works with grpcui -examples.",
            body: [
                h("div", {class: "dlg-choices", "aria-label": "What to export"}, savedS.el, pkS.el, rpcS.el, envS.el),
                h("label", {class: "dlg-switch"}, mdSwitch,
                    h("span", null,
                        h("span", {class: "dlg-label", text: "Include metadata and secret values"}),
                        h("span", {class: "dlg-hint", text: "Headers and secret variables can hold tokens or passwords. Leave this off unless everyone you share the file with should have them."}))),
            ],
            submitLabel: "Export",
            onSubmit: async () => {
                const incl = mdSwitch.checked;
                const want = {saved: savedS.cb.checked, pk: pkS.cb.checked, rpc: rpcS.cb.checked, env: envS.cb.checked};
                if (!want.saved && !want.pk && !want.rpc && !want.env) {
                    throw new Error("Choose something to export.");
                }
                const stamp = new Date().toISOString().slice(0, 10);
                const note = incl ? "Metadata and secrets included." : "Metadata and secret values left out.";
                if (want.saved && !want.pk && !want.rpc && !want.env) {
                    const out = savedList.map(s => exportShape(s, incl));
                    download("grpcui-saved-requests-" + stamp + ".json", JSON.stringify(out, null, 2) + "\n");
                    toast("Exported " + plural(out.length, "saved request"), {variant: "success", description: note});
                    return;
                }
                const out = {grpcui: 1, exportedAt: new Date().toISOString()};
                const counts = [];
                const pkIds = new Set(want.pk ? pkList.map(f => f.id) : []);
                if (want.rpc) {
                    out.rpcFlows = rpcFlows.map(f => exportRpcFlow(f, incl));
                    rpcFlows.forEach(f => ((f.flow && f.flow.steps) || []).forEach(st => {
                        const pf = st.type === "passkey" ? passkeyFlowFor(st) : null;
                        if (pf) {
                            pkIds.add(pf.id);
                        }
                    }));
                    counts.push(plural(out.rpcFlows.length, "flow"));
                }
                if (pkIds.size) {
                    out.passkeyFlows = flows.filter(f => pkIds.has(f.id)).map(f => exportPasskeyFlow(f, incl));
                    counts.push(plural(out.passkeyFlows.length, "passkey flow"));
                }
                if (want.env) {
                    out.environments = envList.map(e => exportEnvironment(e, incl));
                    counts.push(plural(out.environments.length, "environment"));
                }
                if (want.saved) {
                    out.saved = savedList.map(s => exportShape(s, incl));
                    counts.push(plural(out.saved.length, "saved request"));
                }
                download("grpcui-export-" + stamp + ".json", JSON.stringify(out, null, 2) + "\n");
                toast("Exported " + counts.join(", "), {variant: "success", description: note});
            },
        });
    }

    // Imports a file written by Export: a list of saved requests (or an
    // -examples file), or an export of several kinds of things.
    function importSavedFile(file) {
        const reader = new FileReader();
        reader.addEventListener("load", async () => {
            let parsed;
            try {
                parsed = JSON.parse(String(reader.result));
            } catch (e) {
                toast("That file isn't valid JSON", {variant: "error", description: file.name});
                return;
            }
            if (parsed && !Array.isArray(parsed) && typeof parsed === "object" && parsed.grpcui) {
                await importBundle(parsed, file.name);
                return;
            }
            const list = Array.isArray(parsed) ? parsed : (parsed && Array.isArray(parsed.items) ? parsed.items : null);
            if (!list) {
                toast("That file doesn't hold anything grpcui can import", {variant: "error", description: "Expected a file written by Export."});
                return;
            }
            try {
                const res = await importSavedItems(list);
                toast("Imported " + plural(res.imported, "saved request"), {
                    variant: "success",
                    description: res.notes.length ? res.notes.join(" ") : file.name,
                });
            } catch (e) {
                toast("Couldn't import " + file.name, {variant: "error", description: e.message});
            }
        });
        reader.addEventListener("error", () => toast("Couldn't read " + file.name, {variant: "error"}));
        reader.readAsText(file);
    }

    async function importSavedItems(list) {
        const items = list.map(normalizeSaved);
        const res = await savedStore.importItems(items);
        await reloadSaved();
        const imported = res && typeof res.imported === "number" ? res.imported : items.length;
        const skipped = res && typeof res.skipped === "number" ? res.skipped : 0;
        const renamedN = res && typeof res.renamed === "number" ? res.renamed : 0;
        const notes = [];
        if (skipped) {
            notes.push(plural(skipped, "duplicate") + " already saved, so skipped.");
        }
        if (renamedN) {
            notes.push(plural(renamedN, "request") + " had the name of a different saved request, so " + (renamedN === 1 ? "it got" : "they got") + " a number added, like “Name (2)”.");
        }
        return {imported: imported, notes: notes};
    }

    async function importBundle(b, fileName) {
        const counts = [];
        const notes = [];
        const describe = (res, word) => {
            counts.push(plural(res.imported || 0, word));
            if (res.skipped) {
                notes.push(plural(res.skipped, word) + " already there, so skipped.");
            }
            if (res.renamed) {
                notes.push(plural(res.renamed, word) + " renamed to avoid a clash, like “Name (2)”.");
            }
        };
        try {
            if (Array.isArray(b.environments) && b.environments.length) {
                const res = await envStore.importItems(b.environments.map(e => ({name: e.name, global: !!e.global, vars: e.vars || []})));
                describe(res, "environment");
                await reloadEnvironments();
                if (b.environments.some(e => (e.vars || []).some(v => v.secret && !v.value))) {
                    notes.push("Secret values weren't in the file: fill them in under Variables.");
                }
            }
            // exported name -> id here, to relink the flows' passkey steps
            const pkIds = new Map();
            if (Array.isArray(b.passkeyFlows) && b.passkeyFlows.length) {
                if (!passkeysAvailable()) {
                    notes.push("Passkey flows need grpcui's database, so they weren't imported.");
                } else {
                    const items = b.passkeyFlows.map(f => ({name: f.name, kind: f.kind, flow: f.flow}));
                    const res = await storageAPI("/flows/import", {method: "POST", body: {items: items}});
                    (res.items || []).forEach((it, i) => pkIds.set(items[i].name, it.id));
                    describe(res, "passkey flow");
                    await reloadPasskeys();
                }
            }
            if (Array.isArray(b.rpcFlows) && b.rpcFlows.length) {
                let unlinked = 0;
                const items = b.rpcFlows.map(f => {
                    const flow = JSON.parse(JSON.stringify(f.flow || {steps: []}));
                    (flow.steps || []).forEach(st => {
                        if (st.type === "passkey" && st.passkeyFlow) {
                            const known = flows.find(x => x.name === st.passkeyFlow);
                            const id = pkIds.get(st.passkeyFlow) || (known && known.id);
                            if (id) {
                                st.passkeyFlowId = id;
                                delete st.passkeyFlow;
                            } else {
                                unlinked++;
                            }
                        }
                    });
                    return {name: f.name, flow: flow};
                });
                const res = await rpcFlowStore.importItems(items);
                describe(res, "flow");
                await reloadRpcFlows();
                if (unlinked) {
                    notes.push(plural(unlinked, "passkey step") + " name a passkey flow that isn't here. Edit those flows to choose one.");
                }
            }
            if (Array.isArray(b.saved) && b.saved.length) {
                const res = await importSavedItems(b.saved);
                counts.push(plural(res.imported, "saved request"));
                notes.push(...res.notes);
            }
        } catch (e) {
            toast("Couldn't import all of " + fileName, {variant: "error",
                description: (counts.length ? "Imported " + counts.join(", ") + " before this failed: " : "") + e.message});
            return;
        }
        toast(counts.length ? "Imported " + counts.join(", ") : "Nothing to import", {
            variant: counts.length ? "success" : "default",
            description: notes.length ? notes.join(" ") : fileName,
        });
    }

    // ---------------------------------------------------------------------
    // Examples (only served by the standalone handler, from -examples)
    // ---------------------------------------------------------------------

    api("examples")
        .then(data => {
            if (Array.isArray(data)) {
                examples = data;
            }
        })
        .catch(e => {
            if (debug) {
                console.log("no examples: " + e.message);
            }
        });

    // one after the other, so that only one of them decides whether the
    // database is reachable
    loadHistory().then(reloadSaved);

    // ---------------------------------------------------------------------
    // Collections kept in grpcui's database, or in this browser without one
    // (environments and RPC flows)
    // ---------------------------------------------------------------------

    // opts: {path, localKey, what, uniqueNames, contentKey(item), seed(items),
    // fallBack()}. If fallBack returns false, list throws when the database
    // can't be reached, instead of using this browser's items from then on.
    function makeCollection(opts) {
        let remote = !!storageURI;
        const local = () => {
            let items = storage.getJSON(opts.localKey, []);
            if (!Array.isArray(items)) {
                items = [];
            }
            return opts.seed ? opts.seed(items) : items;
        };
        const write = items => {
            if (!storage.setJSON(opts.localKey, items)) {
                throw new Error("This browser's storage is full or turned off.");
            }
        };
        const nextId = items => items.reduce((m, x) => Math.max(m, x.id || 0), 0) + 1;
        const taken = (items, name, id) => opts.uniqueNames && items.some(x => x.id !== id && x.name === name);
        const numbered = /^(.*) \((\d+)\)$/;
        return {
            get remote() {
                return remote;
            },
            async list() {
                if (remote) {
                    try {
                        const res = await storageAPI(opts.path);
                        return (res && Array.isArray(res.items)) ? res.items : [];
                    } catch (e) {
                        if (opts.fallBack && !opts.fallBack() && e.status !== 404 && e.status !== 405) {
                            throw e;
                        }
                        if (debug) {
                            console.warn("couldn't load " + opts.what + " from the database", e);
                        }
                        remote = false;
                    }
                }
                return local();
            },
            async create(body) {
                if (remote) {
                    return storageAPI(opts.path, {method: "POST", body: body});
                }
                const items = local();
                if (taken(items, body.name)) {
                    throw new Error("There is already one named “" + body.name + "”.");
                }
                const now = new Date().toISOString();
                const stored = Object.assign({}, body, {id: nextId(items), createdAt: now, updatedAt: now});
                items.push(stored);
                write(items);
                return stored;
            },
            async update(id, body) {
                if (remote) {
                    return storageAPI(opts.path + "/" + encodeURIComponent(id), {method: "PUT", body: body});
                }
                const items = local();
                const i = items.findIndex(x => x.id === id);
                if (i < 0) {
                    throw new Error("It no longer exists.");
                }
                if (!items[i].global && taken(items, body.name, id)) {
                    throw new Error("There is already one named “" + body.name + "”.");
                }
                items[i] = Object.assign({}, items[i], body, {id: id, global: !!items[i].global, updatedAt: new Date().toISOString()});
                if (items[i].global) {
                    items[i].name = "Globals";
                }
                write(items);
                return items[i];
            },
            async remove(id) {
                if (remote) {
                    try {
                        await storageAPI(opts.path + "/" + encodeURIComponent(id), {method: "DELETE"});
                    } catch (e) {
                        if (e.status !== 404) {
                            throw e;
                        }
                    }
                    return;
                }
                write(local().filter(x => x.id !== id || x.global));
            },
            // Imports like the server does: same name (or "name (N)") and
            // content is skipped, a name clash gets a number. Returns
            // {imported, skipped, renamed, items: [{id, name, added}]}.
            async importItems(list) {
                if (remote) {
                    return storageAPI(opts.path + "/import", {method: "POST", body: {items: list}});
                }
                const items = local();
                const res = {imported: 0, skipped: 0, renamed: 0, items: []};
                const now = new Date().toISOString();
                for (const it of list) {
                    if (it.global) {
                        const g = items.find(x => x.global);
                        const have = new Set(g.vars.map(v => v.name));
                        const add = (it.vars || []).filter(v => !have.has(v.name));
                        g.vars = g.vars.concat(add);
                        add.length ? res.imported++ : res.skipped++;
                        res.items.push({id: g.id, name: g.name, added: add.length > 0});
                        continue;
                    }
                    const key = opts.contentKey(it);
                    const same = items.find(x => !x.global && opts.contentKey(x) === key &&
                        (x.name === it.name || ((numbered.exec(x.name) || [])[1] === it.name && Number(numbered.exec(x.name)[2]) >= 2)));
                    if (same) {
                        res.skipped++;
                        res.items.push({id: same.id, name: same.name, added: false});
                        continue;
                    }
                    let name = it.name;
                    if (items.some(x => x.name === name)) {
                        let n = 2;
                        while (items.some(x => x.name === it.name + " (" + n + ")")) {
                            n++;
                        }
                        name = it.name + " (" + n + ")";
                        res.renamed++;
                    }
                    const stored = Object.assign({}, it, {name: name, id: nextId(items), createdAt: now, updatedAt: now});
                    delete stored.global;
                    items.push(stored);
                    res.imported++;
                    res.items.push({id: stored.id, name: name, added: true});
                }
                write(items);
                return res;
            },
        };
    }

    // ---------------------------------------------------------------------
    // Variables
    //
    // "{{name}}" in a request body, in metadata (at any scope) or in a flow
    // step is replaced with the variable's value when the request is sent.
    // Variables come from the global environment, then the selected
    // environment (which wins), then values a running RPC flow extracted.
    // What is shown, saved and kept as a draft keeps the "{{name}}".
    // ---------------------------------------------------------------------

    const VAR_RE = /\{\{\s*([^{}\s]+)\s*\}\}/g;
    const WHOLE_VAR_RE = /^\{\{\s*([^{}\s]+)\s*\}\}$/;

    const ENVIRONMENTS_KEY = `grpcui-environments-${host}`;
    const envStore = makeCollection({
        path: "/environments",
        localKey: ENVIRONMENTS_KEY,
        // the selected environment is one of the database's
        fallBack: () => !settingsRemote,
        what: "environments",
        uniqueNames: true,
        contentKey: e => canonicalJSON((e.vars || []).map(v => ({name: v.name, value: v.value || "", enabled: v.enabled !== false, secret: !!v.secret}))),
        seed: items => items.some(x => x.global) ? items : [{id: items.reduce((m, x) => Math.max(m, x.id || 0), 0) + 1, name: "Globals", global: true, vars: []}].concat(items),
    });
    let environments = [];
    let activeEnvId = settingsRemote ? 0 : Number(storage.get(KEYS.env)) || 0;
    const envSelect = qs("#gu-env");

    const globalEnv = () => environments.find(e => e.global) || {vars: []};
    const activeEnv = () => environments.find(e => !e.global && e.id === activeEnvId) || null;

    // name -> value of every variable in effect
    // The variables in effect: globals, then the selected environment, then
    // runVars (a Map of an RPC flow run's own values), each overriding the
    // ones before.
    function resolveVars(runVars) {
        const out = new Map();
        const add = env => (env && env.vars || []).forEach(v => {
            if (v.enabled !== false && v.name) {
                out.set(v.name, v.value || "");
            }
        });
        add(globalEnv());
        add(activeEnv());
        if (runVars) {
            runVars.forEach((v, k) => out.set(k, v));
        }
        return out;
    }

    // Replaces {{name}} in a string, always with text. Header names and
    // values and object keys can't be anything else.
    function substituteText(value, vars, missing) {
        return String(value).replace(VAR_RE, (m, name) => {
            if (vars.has(name)) {
                return vars.get(name);
            }
            const dyn = dynamicValue(name);
            if (dyn !== undefined) {
                return dyn;
            }
            if (missing) {
                missing.add(name);
            }
            return m;
        });
    }

    // Replaces {{name}} in strings (object keys too) anywhere in value.
    // Names with no variable are left as they are and added to missing.
    function substitute(value, vars, missing) {
        if (typeof value === "string") {
            if (value.indexOf("{{") < 0) {
                return value;
            }
            const whole = WHOLE_VAR_RE.exec(value);
            if (whole && !vars.has(whole[1]) && dynamicValue(whole[1]) !== undefined) {
                return dynamicValue(whole[1]);
            }
            if (whole && vars.has(whole[1])) {
                // a variable holding a JSON object or array fills a message field
                const v = vars.get(whole[1]);
                if (/^\s*[[{]/.test(v)) {
                    try {
                        return JSON.parse(v);
                    } catch (e) {
                        // not JSON: use the text
                    }
                }
                return v;
            }
            return substituteText(value, vars, missing);
        }
        if (Array.isArray(value)) {
            return value.map(v => substitute(v, vars, missing));
        }
        if (value && typeof value === "object") {
            const out = {};
            for (const k of Object.keys(value)) {
                out[substituteText(k, vars, missing)] = substitute(value[k], vars, missing);
            }
            return out;
        }
        return value;
    }

    // A new value for a built-in variable such as $uuid, or undefined.
    function dynamicValue(name) {
        const d = name.charAt(0) === "$" ? fake.dynamic[name.slice(1)] : null;
        return d && Object.prototype.hasOwnProperty.call(fake.dynamic, name.slice(1)) ? d.make() : undefined;
    }

    // A select that inserts a built-in variable into input at the cursor.
    function builtinPicker(input, onChange) {
        const sel = h("select", {class: "select input-sm builtin-pick", "aria-label": "Insert a generated value", "data-tooltip": "Insert a value that is made up each time"},
            h("option", {value: "", text: "Insert…"}),
            Object.keys(fake.dynamic).map(k => h("option", {value: k, text: "{{$" + k + "}} · " + fake.dynamic[k].desc})));
        sel.addEventListener("change", () => {
            if (!sel.value) {
                return;
            }
            const token = "{{$" + sel.value + "}}";
            const at = typeof input.selectionStart === "number" ? input.selectionStart : input.value.length;
            const end = typeof input.selectionEnd === "number" ? input.selectionEnd : at;
            input.value = input.value.slice(0, at) + token + input.value.slice(end);
            sel.value = "";
            input.focus();
            input.setSelectionRange(at + token.length, at + token.length);
            input.dispatchEvent(new Event("input"));
            if (onChange) {
                onChange();
            }
        });
        return sel;
    }

    function substituteMetadata(md, vars, missing) {
        return md.map(m => Object.assign({}, m, {name: substituteText(m.name, vars, missing), value: substituteText(m.value, vars, missing)}));
    }

    function warnMissing(missing) {
        if (missing.size) {
            const names = Array.from(missing);
            toast(plural(names.length, "variable") + " not defined", {
                variant: "error",
                description: names.map(n => "{{" + n + "}}").join(", ") + " " + (names.length === 1 ? "was" : "were") +
                    " sent as written. Define " + (names.length === 1 ? "it" : "them") + " under Variables.",
            });
        }
    }

    // Loads the environments again. Returns the error if that failed; the
    // ones already loaded are kept then.
    async function reloadEnvironments(quiet) {
        let error = null;
        try {
            environments = await envStore.list();
        } catch (e) {
            error = e;
            if (!quiet) {
                toast("Couldn't load variables", {variant: "error", description: e.message});
            }
        }
        environmentsChanged();
        return error;
    }

    function environmentsChanged() {
        if (activeEnvId && !activeEnv()) {
            activeEnvId = 0;
        }
        renderEnvSelect();
        if (varsView) {
            renderVarsSheet();
        }
        updateCurlCommand();
    }

    function setActiveEnv(id) {
        if (settingsState === "loading") {
            settingsReady.then(() => setActiveEnv(id));
            return;
        }
        if (settingsState === "error") {
            renderEnvSelect();
            toast("Couldn't change the environment", {variant: "error", description: settingsError});
            return;
        }
        activeEnvId = id || 0;
        if (settingsRemote && envStore.remote) {
            saveSelectedEnv();
        } else {
            storage.set(KEYS.env, String(activeEnvId));
        }
        renderEnvSelect();
        updateCurlCommand();
    }

    // Updates a stored environment.
    async function updateEnvironment(id, body) {
        settingsEpoch++;
        try {
            return await envStore.update(id, body);
        } finally {
            settingsEpoch++;
        }
    }

    function renderEnvSelect() {
        if (!envSelect) {
            return;
        }
        const others = environments.filter(e => !e.global);
        envSelect.replaceChildren(
            h("option", {value: "0", text: "No environment"}),
            ...others.map(e => h("option", {value: String(e.id), text: e.name})),
            h("option", {value: "manage", text: "Manage variables…"}));
        envSelect.value = String(activeEnv() ? activeEnvId : 0);
        envSelect.classList.toggle("active", !!activeEnv());
    }

    if (envSelect) {
        envSelect.addEventListener("change", () => {
            if (envSelect.value === "manage") {
                renderEnvSelect();
                openVarsSheet();
                return;
            }
            setActiveEnv(Number(envSelect.value));
        });
    }

    // Saves a value into the selected environment ("env", the globals if
    // none is selected) or the globals ("global"), adding the variable if
    // needed.
    async function setVariable(where, name, value, secret) {
        const env = where === "env" && activeEnv() ? activeEnv() : globalEnv();
        if (!env.id) {
            throw new Error("Variables aren't loaded.");
        }
        const vars = (env.vars || []).map(v => Object.assign({}, v));
        const v = vars.find(x => x.name === name);
        if (v) {
            v.value = value;
            v.enabled = true;
            v.secret = v.secret || !!secret;
        } else {
            vars.push({name: name, value: value, enabled: true, secret: !!secret || /token|secret|password|key|auth/i.test(name)});
        }
        const saved = await updateEnvironment(env.id, {name: env.name, global: !!env.global, vars: vars});
        const i = environments.findIndex(e => e.id === env.id);
        if (i >= 0) {
            environments[i] = saved;
        }
        if (varsView) {
            renderVarsSheet();
        }
        return env.global ? "Globals" : env.name;
    }

    // ----- the Variables sheet -----

    let varsView = null; // {current, body, saveTimer, error}

    function cleanVars(rows) {
        const out = [];
        const seen = new Set();
        for (const r of rows) {
            const name = (r.name || "").trim();
            if (!name) {
                continue;
            }
            if (/[{}]/.test(name)) {
                throw new Error("“" + name + "”: names can't contain { or }.");
            }
            if (seen.has(name)) {
                throw new Error("“" + name + "” is defined twice.");
            }
            seen.add(name);
            out.push({name: name, value: r.value || "", enabled: r.enabled !== false, secret: !!r.secret});
        }
        return out;
    }

    function varEditor(rows, onChange) {
        const list = h("div", {class: "md-rows"});
        function rowEl(r) {
            const sw = h("input", {type: "checkbox", class: "switch", checked: r.enabled !== false, "aria-label": "Use this variable", "data-tooltip": "Use this variable"});
            const name = h("input", {class: "input input-sm mono md-name", placeholder: "name", value: r.name || "", spellcheck: "false", autocomplete: "off", "aria-label": "Variable name"});
            const value = h("input", {class: "input input-sm mono md-value", type: r.secret ? "password" : "text", placeholder: "value", value: r.value || "", spellcheck: "false", autocomplete: "off", "aria-label": "Variable value"});
            const secret = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs" + (r.secret ? " on" : ""), "aria-pressed": r.secret ? "true" : "false",
                "aria-label": "Secret", "data-tooltip": "Secret: hide the value, and leave it out of exports unless you choose to include it"}, icon("key", 13));
            const del = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Remove variable", "data-tooltip": "Remove"}, icon("x", 14));
            const el = h("div", {class: "md-row var-row" + (r.enabled === false ? " off" : "")}, sw, name, value, secret, del);
            sw.addEventListener("change", () => {
                r.enabled = sw.checked;
                el.classList.toggle("off", !sw.checked);
                onChange();
            });
            name.addEventListener("input", () => {
                r.name = name.value;
                onChange();
            });
            value.addEventListener("input", () => {
                r.value = value.value;
                onChange();
            });
            secret.addEventListener("click", () => {
                r.secret = !r.secret;
                secret.classList.toggle("on", r.secret);
                secret.setAttribute("aria-pressed", r.secret ? "true" : "false");
                value.type = r.secret ? "password" : "text";
                onChange();
            });
            value.addEventListener("focus", () => {
                if (r.secret) {
                    value.type = "text";
                }
            });
            value.addEventListener("blur", () => {
                if (r.secret) {
                    value.type = "password";
                }
            });
            del.addEventListener("click", () => {
                const i = rows.indexOf(r);
                if (i >= 0) {
                    rows.splice(i, 1);
                }
                el.remove();
                onChange();
            });
            return el;
        }
        const addBtn = h("button", {type: "button", class: "btn btn-ghost btn-xs md-add"}, icon("plus", 14), "Add variable");
        addBtn.addEventListener("click", () => {
            const r = {name: "", value: "", enabled: true, secret: false};
            rows.push(r);
            const el = rowEl(r);
            list.appendChild(el);
            qs(".md-name", el).focus();
        });
        rows.forEach(r => list.appendChild(rowEl(r)));
        return h("div", {class: "md-editor"}, list, addBtn);
    }

    function renderVarsSheet() {
        const v = varsView;
        if (!v) {
            return;
        }
        const env = environments.find(e => e.id === v.current) || globalEnv();
        v.current = env.id;
        const tabs = h("div", {class: "env-tabs", role: "tablist", "aria-label": "Environments"},
            environments.map(e => {
                const b = h("button", {type: "button", role: "tab", class: "env-tab" + (e.id === env.id ? " selected" : ""), "aria-selected": e.id === env.id ? "true" : "false"},
                    e.global ? icon("globe", 13) : null, e.global ? "Globals" : e.name,
                    !e.global && e.id === activeEnvId ? h("span", {class: "gu-dot", "data-tooltip": "Selected"}) : null);
                b.addEventListener("click", async () => {
                    await flushVars();
                    v.current = e.id;
                    renderVarsSheet();
                });
                return b;
            }),
            (() => {
                const add = h("button", {type: "button", class: "btn btn-ghost btn-xs"}, icon("plus", 13), "Environment");
                add.addEventListener("click", newEnvironment);
                return add;
            })());

        const rows = (env.vars || []).map(x => Object.assign({}, x));
        v.rows = rows;
        v.env = env;
        const editor = varEditor(rows, () => scheduleVarsSave());
        const head = [];
        if (env.global) {
            head.push(h("p", {class: "muted text-sm", text: "Global variables are used everywhere. A selected environment's variables replace globals with the same name."}));
        } else {
            const use = h("button", {type: "button", class: "btn btn-xs " + (env.id === activeEnvId ? "btn-secondary" : "btn-outline")},
                env.id === activeEnvId ? icon("check", 13) : null, env.id === activeEnvId ? "Selected" : "Use this environment");
            use.addEventListener("click", () => {
                setActiveEnv(env.id === activeEnvId ? 0 : env.id);
                renderVarsSheet();
            });
            const rename = h("button", {type: "button", class: "btn btn-ghost btn-xs"}, icon("pencil", 13), "Rename");
            rename.addEventListener("click", () => renameEnvironment(env));
            const del = h("button", {type: "button", class: "btn btn-ghost btn-xs"}, icon("trash", 13), "Delete");
            del.addEventListener("click", () => deleteEnvironment(env));
            head.push(h("div", {class: "env-actions"}, use, h("div", {class: "gu-spacer"}), rename, del));
            if (env.source === "assistant") {
                const names = (env.headers || []).map(x => x.name).join(", ");
                head.push(h("p", {class: "muted text-sm", text: "Made by an AI assistant, for its own runs and calls. It can't change this environment while you use it." +
                    (names ? " Its calls also send: " + showHidden(names) + "." : "")}));
            }
        }
        v.error = h("p", {class: "dialog-error", role: "alert"});
        v.error.hidden = true;
        v.body.replaceChildren(tabs, ...head, editor, v.error,
            h("p", {class: "muted text-sm env-help"}, "Write ", h("code", {text: "{{name}}"}),
                " in a request field, a header or a flow step. A variable whose whole value is JSON (an object or list) can fill a message field: set the field to exactly ",
                h("code", {text: "\"{{name}}\""}), " in the JSON editor."),
            h("details", {class: "env-builtins"},
                h("summary", {class: "muted text-sm", text: "Built-in values, made up each time they're used"}),
                h("div", {class: "flow-vars-list"}, Object.keys(fake.dynamic).map(k => h("div", {class: "flow-var"},
                    h("span", {class: "mono", text: "{{$" + k + "}}"}),
                    h("span", {class: "muted text-sm", text: fake.dynamic[k].desc}),
                    h("span", {class: "mono muted text-sm", text: fake.dynamic[k].make()}))))));
    }

    function scheduleVarsSave() {
        if (!varsView) {
            return;
        }
        clearTimeout(varsView.saveTimer);
        varsView.saveTimer = setTimeout(flushVars, 500);
    }

    async function flushVars() {
        const v = varsView;
        if (!v || !v.saveTimer) {
            return;
        }
        clearTimeout(v.saveTimer);
        v.saveTimer = null;
        let vars;
        try {
            vars = cleanVars(v.rows);
        } catch (e) {
            v.error.textContent = e.message;
            v.error.hidden = false;
            return;
        }
        v.error.hidden = true;
        const env = v.env;
        try {
            const saved = await updateEnvironment(env.id, {name: env.name, global: !!env.global, vars: vars});
            const i = environments.findIndex(e => e.id === env.id);
            if (i >= 0) {
                environments[i] = saved;
            }
            updateCurlCommand();
        } catch (e) {
            if (varsView === v) {
                v.error.textContent = "Couldn't save: " + e.message;
                v.error.hidden = false;
            }
        }
    }

    async function newEnvironment() {
        await flushVars();
        const nameF = dialogField("Name", {placeholder: "dev, staging, prod…"});
        await openFormDialog({
            title: "New environment",
            description: "A set of variables you can switch to, like the address and token of one deployment.",
            body: [nameF.el],
            submitLabel: "Create",
            onSubmit: async () => {
                const name = nameF.input.value.trim();
                if (!name) {
                    throw new Error("Give it a name.");
                }
                const created = await envStore.create({name: name, vars: []});
                await reloadEnvironments();
                if (varsView) {
                    varsView.current = created.id;
                    renderVarsSheet();
                }
                if (!activeEnv()) {
                    setActiveEnv(created.id);
                    renderVarsSheet();
                }
            },
        });
    }

    async function renameEnvironment(env) {
        await flushVars();
        const nameF = dialogField("Name", {value: env.name});
        await openFormDialog({
            title: "Rename environment",
            body: [nameF.el],
            submitLabel: "Rename",
            onSubmit: async () => {
                const name = nameF.input.value.trim();
                if (!name) {
                    throw new Error("Give it a name.");
                }
                const cur = environments.find(e => e.id === env.id) || env;
                await updateEnvironment(env.id, {name: name, vars: cur.vars || []});
                await reloadEnvironments();
            },
        });
    }

    async function deleteEnvironment(env) {
        const ok = await confirmDialog({
            title: "Delete “" + env.name + "”?",
            description: "Its " + plural((env.vars || []).length, "variable") + " are deleted too. You can't undo this.",
            confirmLabel: "Delete",
            destructive: true,
        });
        if (!ok) {
            return;
        }
        if (varsView) {
            clearTimeout(varsView.saveTimer);
            varsView.saveTimer = null;
        }
        try {
            await envStore.remove(env.id);
            if (activeEnvId === env.id) {
                setActiveEnv(0);
            }
            await reloadEnvironments();
        } catch (e) {
            toast("Couldn't delete the environment", {variant: "error", description: e.message});
        }
    }

    function openVarsSheet() {
        const body = h("div", {class: "vars-sheet"});
        const exportBtn = h("button", {type: "button", class: "btn btn-outline btn-sm"}, icon("download", 14), "Export…");
        exportBtn.addEventListener("click", () => {
            flushVars();
            openExportDialog({environments: true});
        });
        openSheet({
            title: "Variables",
            description: (envStore.remote ? "Kept in grpcui's database on this computer." : "Kept in this browser.") +
                " Use them as {{name}} in requests, metadata and flows.",
            body: body,
            footer: [h("div", {class: "gu-spacer"}), exportBtn],
            onClose: () => {
                flushVars();
                varsView = null;
                settingsEditorClosed();
            },
        });
        varsView = {current: activeEnv() ? activeEnvId : globalEnv().id, body: body, saveTimer: null};
        renderVarsSheet();
    }

    // built-in values can be typed in the JSON editor too
    qs("#gu-json-format").before(builtinPicker(els.raw));

    const varsBtn = qs("#gu-vars-btn");
    if (varsBtn) {
        varsBtn.addEventListener("click", openVarsSheet);
    }

    // ---------------------------------------------------------------------
    // Loading and saving settings
    //
    // Settings are the headers of each scope and the selected environment.
    // They are kept in grpcui's database, where an AI assistant's calls use
    // them too, or in this browser without one. No call is sent before they
    // are loaded, since it would lack headers without saying so.
    // ---------------------------------------------------------------------

    const SETTINGS_NOT_LOADED = "Couldn't load your headers from grpcui's database, so the call wasn't sent.";
    const SCOPE_SAVE_DELAY_MS = 500;
    let settingsError = "";
    // changes when something is saved, so that settings fetched meanwhile
    // are known to be out of date
    let settingsEpoch = 0;
    const dirtyScopes = new Map(); // scope -> timer, not saved yet
    const savers = new Map(); // what is being saved -> {next, done}

    function textHash(text) {
        let n = 5381;
        for (let i = 0; i < text.length; i++) {
            n = ((n * 33) ^ text.charCodeAt(i)) >>> 0;
        }
        return text.length + "-" + n.toString(36);
    }

    const settingsURL = () => "/settings?target=" + encodeURIComponent(serverID);

    // Fetches the settings, after handing over what this browser kept by
    // itself before they were in the database. An old page can still write
    // there, so this is done again when that changes.
    async function fetchSettings() {
        const old = storage.get(KEYS.metadata) || "";
        const doneKey = KEYS.metadata + "-migrated";
        if (storage.get(doneKey) === textHash(old)) {
            return storageAPI(settingsURL());
        }
        const body = {target: serverID, scopes: localScopes()};
        const envId = Number(storage.get(KEYS.env)) || 0;
        // with environments of its own, this browser's ids are not the
        // database's
        if (envId && storage.get(ENVIRONMENTS_KEY) === null) {
            body.environmentId = envId;
        }
        const res = await storageAPI("/settings/import", {method: "POST", body: body});
        storage.set(doneKey, textHash(old));
        storage.remove(KEYS.env);
        if (res.skipped.length) {
            toast("Some headers weren't moved", {
                variant: "error",
                description: "This browser had other headers for " + res.skipped.map(scopeName).join(", ") +
                    " than grpcui's database. The database's are used.",
            });
        }
        return res.settings;
    }

    function useSettings(set) {
        mdScopes = (set && set.scopes) || {};
        activeEnvId = (set && set.environmentId) || 0;
    }

    let envShown = false; // whether the page has shown the selected environment

    function settingsChanged() {
        envShown = true;
        environmentsChanged();
        updateScopeCounts();
        refreshMetadataViews();
    }

    function loadSettings() {
        settingsState = "loading";
        settingsReady = (async () => {
            // when trying again, save edits made while they were loaded
            flushScopes();
            await Promise.all(Array.from(savers.values()).map(v => v.done));
            try {
                if (settingsRemote) {
                    try {
                        useSettings(await fetchSettings());
                    } catch (e) {
                        if (e.status !== 404 && e.status !== 405) {
                            throw e;
                        }
                        // the page's storage API has no settings
                        settingsRemote = false;
                        mdScopes = localScopes();
                        activeEnvId = Number(storage.get(KEYS.env)) || 0;
                    }
                }
                const e = await reloadEnvironments(true);
                if (e) {
                    throw e;
                }
                settingsState = "ready";
            } catch (e) {
                settingsState = "error";
                settingsError = e.message;
                if (debug) {
                    console.trace(e);
                }
                toast("Couldn't load your headers and variables", {variant: "error", description: e.message});
            }
            settingsChanged();
        })();
        return settingsReady;
    }

    // Waits for the settings, trying once more if they couldn't be loaded.
    // Returns why calls can't be sent, or "": not with another environment
    // than the page showed when the user started the call.
    async function settingsForSending(anyEnv) {
        const before = envShown ? activeEnvId : null;
        await settingsReady;
        if (settingsState === "error") {
            await loadSettings();
        }
        if (settingsState !== "ready") {
            return SETTINGS_NOT_LOADED;
        }
        if (!anyEnv && before !== null && activeEnvId !== before) {
            const env = activeEnv();
            return (env ? "The environment is " + env.name : "No environment is selected") + " now, not the one shown before. Check it and try again.";
        }
        return "";
    }

    // Runs send, but never two at a time for the same key: while one runs,
    // only the last of those asked for is kept, so the last one always wins.
    // Resolves when none is left, to the error if the last one failed.
    function latestOnly(key, send, onFail) {
        let saver = savers.get(key);
        if (saver) {
            saver.next = send;
            return saver.done;
        }
        saver = {next: send, done: null};
        savers.set(key, saver);
        saver.done = (async () => {
            let error = null;
            while (saver.next) {
                const run = saver.next;
                saver.next = null;
                settingsEpoch++;
                try {
                    await run();
                    error = null;
                } catch (e) {
                    error = e;
                }
                settingsEpoch++;
            }
            savers.delete(key);
            if (error) {
                onFail(error);
            }
            return error;
        })();
        return saver.done;
    }

    function putScope(key, keepalive) {
        const rows = rowsFor(key).map(r => ({name: r.name || "", value: r.value || "", enabled: r.enabled !== false}));
        return storageAPI("/settings/scope", {method: "PUT", body: {target: serverID, scope: key, headers: rows}, keepalive: keepalive});
    }

    function saveRemoteScope(key, now) {
        clearTimeout(dirtyScopes.get(key));
        if (!now) {
            dirtyScopes.set(key, setTimeout(() => saveRemoteScope(key, true), SCOPE_SAVE_DELAY_MS));
            return Promise.resolve(null);
        }
        dirtyScopes.set(key, null);
        return latestOnly("scope " + key, async () => {
            const timer = dirtyScopes.get(key);
            if (!timer) {
                dirtyScopes.delete(key);
            }
            try {
                await putScope(key);
            } catch (e) {
                if (!dirtyScopes.has(key)) {
                    dirtyScopes.set(key, null); // still to be saved
                }
                throw e;
            }
        }, e => toast("Couldn't save headers", {variant: "error", description: e.message}));
    }

    function flushScopes() {
        Array.from(dirtyScopes.keys()).forEach(key => saveRemoteScope(key, true));
    }

    function saveSelectedEnv() {
        latestOnly("environment",
            () => storageAPI("/settings/environment", {method: "PUT", body: {target: serverID, environmentId: activeEnvId}}),
            async e => {
                toast("Couldn't change the environment", {variant: "error", description: e.message});
                // show the one the database has: the assistant's calls use it
                try {
                    const epoch = settingsEpoch;
                    const set = await storageAPI(settingsURL());
                    if (epoch === settingsEpoch) {
                        activeEnvId = set.environmentId;
                        environmentsChanged();
                    } else {
                        refreshSettings();
                    }
                } catch (e2) {
                    settingsState = "error";
                    settingsError = e2.message;
                }
            });
    }

    // Fetches settings and environments that may have changed elsewhere (in
    // another page, for example). Editors work on what is loaded, so this
    // waits until they are closed and everything is saved.
    let refreshWanted = false;
    let refreshing = false;
    const editingSettings = () => openScopeSheets > 0 || !!varsView || dirtyScopes.size > 0 || savers.size > 0;

    async function refreshSettings() {
        refreshWanted = true;
        if (refreshing || !settingsRemote) {
            return;
        }
        if (settingsState === "error" && openScopeSheets === 0 && !varsView) {
            refreshWanted = false;
            await loadSettings();
            return;
        }
        refreshing = true;
        try {
            await settingsReady;
            while (refreshWanted && settingsState === "ready") {
                await Promise.all(Array.from(savers.values()).map(v => v.done));
                if (editingSettings()) {
                    return; // settingsEditorClosed comes back to it
                }
                const epoch = settingsEpoch;
                refreshWanted = false;
                const [set, envs] = await Promise.all([storageAPI(settingsURL()), envStore.list()]);
                if (epoch !== settingsEpoch || editingSettings()) {
                    refreshWanted = true; // may be out of date
                    continue;
                }
                environments = envs;
                useSettings(set);
                settingsChanged();
            }
        } catch (e) {
            // what is loaded stays; the next change or visit tries again
            if (debug) {
                console.trace(e);
            }
        } finally {
            refreshing = false;
        }
    }

    // Called when a sheet that edits settings closes.
    function settingsEditorClosed() {
        flushScopes();
        if (refreshWanted) {
            refreshSettings();
        }
    }

    if (settingsRemote) {
        document.addEventListener("visibilitychange", () => {
            if (!document.hidden) {
                flushScopes();
                refreshSettings();
            }
        });
        window.addEventListener("pagehide", () => {
            const keys = new Set(dirtyScopes.keys());
            for (const k of savers.keys()) {
                if (k.startsWith("scope ")) {
                    keys.add(k.slice(6));
                }
            }
            keys.forEach(k => putScope(k, true).catch(() => {}));
        });
    }
    loadSettings();

    // ---------------------------------------------------------------------
    // Passkey flows
    //
    // A flow runs a passkey ceremony against the server. It calls a "begin"
    // RPC, builds WebAuthn options from fields of its response, has a passkey
    // create a credential (registration) or sign the challenge (login), then
    // calls a "finish" RPC with fields filled in from the result.
    //
    // Passkeys come from grpcui's virtual authenticator, which works for any
    // site and keeps its keys in grpcui's database, or from this browser
    // (Touch ID, a security key), which only works for this page's own host.
    // Flows and passkeys need grpcui's database.
    // ---------------------------------------------------------------------

    const passkeysBtn = qs("#gu-passkeys-btn");
    let flows = [];
    let passkeys = [];
    let passkeyView = null; // set while the Passkeys sheet is open
    const schemaCache = new Map();

    function passkeysAvailable() {
        return !!storageURI && useRemote;
    }

    // What a passkey needs, per kind of flow. names are normalized field
    // names (see norm) used to guess the mapping.
    const OPTION_FIELDS = {
        register: [
            {key: "challenge", label: "challenge", binary: true, required: true, names: ["challenge"]},
            {key: "rp.id", label: "rp.id", names: ["rpid", "relyingpartyid"], hint: "Defaults to the origin's host"},
            {key: "rp.name", label: "rp.name", names: ["rpname", "relyingpartyname"], hint: "Defaults to rp.id"},
            {key: "user.id", label: "user.id", binary: true, required: true, names: ["userid", "userhandle"]},
            {key: "user.name", label: "user.name", required: true, names: ["username", "name", "email", "login"]},
            {key: "user.displayName", label: "user.displayName", names: ["displayname", "userdisplayname"], hint: "Defaults to user.name"},
            {key: "excludeCredentials", label: "excludeCredentials[].id", binary: true, list: true,
                names: ["excludecredentials", "excludecredentialids", "existingcredentialids", "excludedcredentials", "existingcredentials", "credentialids"]},
        ],
        login: [
            {key: "challenge", label: "challenge", binary: true, required: true, names: ["challenge"]},
            {key: "rpId", label: "rpId", names: ["rpid", "relyingpartyid"], hint: "Defaults to the origin's host"},
            {key: "allowCredentials", label: "allowCredentials[].id", binary: true, list: true,
                names: ["allowcredentials", "allowedcredentials", "allowcredentialids", "allowedcredentialids", "credentialids"],
                hint: "Empty lets any passkey for the site answer"},
        ],
    };
    const WHOLE_NAMES = ["options", "optionsjson", "publickey", "creationoptions", "requestoptions", "publickeyoptions",
        "credentialcreationoptions", "credentialrequestoptions", "webauthnoptions", "challengeoptions"];

    // What a passkey returns, per kind of flow.
    const CREDENTIAL_PARTS = {
        register: [
            {key: "id", label: "credential ID", binary: true, names: ["credentialid", "id", "rawid", "credid"]},
            {key: "response.clientDataJSON", label: "clientDataJSON", binary: true, names: ["clientdatajson", "clientdata"]},
            {key: "response.attestationObject", label: "attestationObject", binary: true, names: ["attestationobject", "attestation"]},
            {key: "response.authenticatorData", label: "authenticatorData", binary: true, names: ["authenticatordata", "authdata"]},
            {key: "response.transports", label: "transports", list: true, names: ["transports"]},
            {key: "response.publicKey", label: "publicKey", binary: true, names: ["publickey"]},
            {key: "response.publicKeyAlgorithm", label: "publicKeyAlgorithm", names: ["publickeyalgorithm", "algorithm", "alg"]},
            {key: "$json", label: "whole credential (JSON)", names: ["credential", "credentialjson", "response", "responsejson",
                "registrationresponse", "attestationresponse", "publickeycredential"]},
        ],
        login: [
            {key: "id", label: "credential ID", binary: true, names: ["credentialid", "id", "rawid", "credid"]},
            {key: "response.clientDataJSON", label: "clientDataJSON", binary: true, names: ["clientdatajson", "clientdata"]},
            {key: "response.authenticatorData", label: "authenticatorData", binary: true, names: ["authenticatordata", "authdata"]},
            {key: "response.signature", label: "signature", binary: true, names: ["signature", "sig"]},
            {key: "response.userHandle", label: "userHandle", binary: true, names: ["userhandle"]},
            {key: "$json", label: "whole credential (JSON)", names: ["credential", "credentialjson", "response", "responsejson",
                "assertion", "assertionresponse", "authenticationresponse", "publickeycredential"]},
        ],
    };

    const norm = s => String(s || "").toLowerCase().replace(/[^a-z0-9]/g, "");
    const lastSeg = p => p.slice(p.lastIndexOf(".") + 1);
    const flowKindLabel = k => k === "register" ? "Create passkey" : "Sign in";

    // ----- binary values -----

    function b64ToBytes(s) {
        s = String(s).trim().replace(/-/g, "+").replace(/_/g, "/").replace(/=+$/, "");
        while (s.length % 4) {
            s += "=";
        }
        const bin = atob(s);
        const out = new Uint8Array(bin.length);
        for (let i = 0; i < bin.length; i++) {
            out[i] = bin.charCodeAt(i);
        }
        return out;
    }

    function bytesToB64(b) {
        b = new Uint8Array(b);
        let s = "";
        for (let i = 0; i < b.length; i++) {
            s += String.fromCharCode(b[i]);
        }
        return btoa(s);
    }

    function bytesToB64url(b) {
        return bytesToB64(b).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
    }

    const B64_RE = /^[A-Za-z0-9+/_-]+={0,2}$/;

    // Turns a field value into a WebAuthn binary value (base64url). enc is
    // "auto", "base64", "text" or "hex"; auto reads bytes fields as bytes and
    // string fields as base64url (the WebAuthn convention), falling back to
    // the text's UTF-8 bytes.
    function toBinary(value, enc, fieldType) {
        if (typeof value !== "string") {
            throw new Error("expected text, got " + describeType(value));
        }
        enc = enc || "auto";
        if (enc === "text") {
            return bytesToB64url(new TextEncoder().encode(value));
        }
        if (enc === "hex") {
            const hex = value.replace(/\s+/g, "");
            if (!/^([0-9a-fA-F]{2})*$/.test(hex)) {
                throw new Error("not hex");
            }
            return bytesToB64url(new Uint8Array(hex.match(/../g) ? hex.match(/../g).map(x => parseInt(x, 16)) : []));
        }
        if (enc === "base64" || fieldType === "bytes") {
            try {
                return bytesToB64url(b64ToBytes(value));
            } catch (e) {
                throw new Error("not base64");
            }
        }
        if (B64_RE.test(value)) {
            try {
                return bytesToB64url(b64ToBytes(value));
            } catch (e) {
                // not base64 after all: use the text
            }
        }
        return bytesToB64url(new TextEncoder().encode(value));
    }

    function shortID(b64) {
        return b64 && b64.length > 14 ? b64.slice(0, 6) + "…" + b64.slice(-6) : (b64 || "");
    }

    // ----- schemas and paths -----

    function methodSchema(svc, method) {
        const k = svc + "." + method;
        if (!schemaCache.has(k)) {
            schemaCache.set(k, api(metadataURI + "?method=" + encodeURIComponent(k)).catch(e => {
                schemaCache.delete(k);
                throw e;
            }));
        }
        return schemaCache.get(k);
    }

    // Message types shown as one value rather than as their fields.
    const LEAF_MESSAGES = new Set([
        "google.protobuf.Struct", "google.protobuf.Value", "google.protobuf.ListValue", "google.protobuf.Any",
        "google.protobuf.Timestamp", "google.protobuf.Duration", "google.protobuf.FieldMask",
        "google.protobuf.StringValue", "google.protobuf.BytesValue", "google.protobuf.BoolValue",
        "google.protobuf.Int32Value", "google.protobuf.Int64Value", "google.protobuf.UInt32Value",
        "google.protobuf.UInt64Value", "google.protobuf.DoubleValue", "google.protobuf.FloatValue",
    ]);
    const WRAPPED = {"google.protobuf.StringValue": "string", "google.protobuf.BytesValue": "bytes"};

    // The fields of a message type, nested messages flattened into dotted
    // paths: [{path, type, isArray}]. Responses use proto names (grpcui
    // writes them that way); requests use JSON names, like the form.
    function schemaLeaves(schema, type, protoNames) {
        const out = [];
        if (!schema || !type) {
            return out;
        }
        const walk = (t, prefix, depth, seen) => {
            const visit = f => {
                const name = protoNames ? (f.protoName || f.name) : f.name;
                const path = prefix ? prefix + "." + name : name;
                if (f.isMessage && !f.isArray && !f.isMap && !LEAF_MESSAGES.has(f.type) && depth < 4 && !seen.has(f.type)) {
                    walk(f.type, path, depth + 1, new Set(seen).add(f.type));
                } else if (!f.isMap) {
                    out.push({path: path, type: WRAPPED[f.type] || f.type, isArray: !!f.isArray});
                }
            };
            for (const f of (schema.messageTypes || {})[t] || []) {
                if (isOneOf(f)) {
                    (f.oneOfFields || []).forEach(visit);
                } else {
                    visit(f);
                }
            }
        };
        walk(type, "", 0, new Set([type]));
        return out;
    }

    function leafLabel(l) {
        const t = l.type.startsWith("google.protobuf.") ? l.type.slice(16) : l.type.slice(l.type.lastIndexOf(".") + 1);
        return l.path + "  ·  " + t + (l.isArray ? "[]" : "");
    }

    // The parts of a field path like "items[2].name" or "a.b": names and
    // list indexes.
    function pathParts(path) {
        const out = [];
        for (const seg of String(path).split(".")) {
            const m = /^([^[\]]*)((?:\[\d+\])*)$/.exec(seg);
            if (!m) {
                out.push(seg);
                continue;
            }
            if (m[1]) {
                out.push(m[1]);
            }
            for (const ix of m[2].match(/\d+/g) || []) {
                out.push(Number(ix));
            }
        }
        return out;
    }

    function getPath(obj, path) {
        let v = obj;
        for (const p of pathParts(path)) {
            if (v === null || typeof v !== "object") {
                return undefined;
            }
            v = v[p];
        }
        return v;
    }

    // gRPC status code names, by number.
    const GRPC_CODES = ["OK", "CANCELLED", "UNKNOWN", "INVALID_ARGUMENT", "DEADLINE_EXCEEDED", "NOT_FOUND", "ALREADY_EXISTS",
        "PERMISSION_DENIED", "RESOURCE_EXHAUSTED", "FAILED_PRECONDITION", "ABORTED", "OUT_OF_RANGE", "UNIMPLEMENTED",
        "INTERNAL", "UNAVAILABLE", "DATA_LOSS", "UNAUTHENTICATED"];

    // The status code name (like "ALREADY_EXISTS") of a response's error.
    function grpcCodeName(err) {
        if (!err) {
            return "";
        }
        if (typeof err.code === "number" && GRPC_CODES[err.code]) {
            return GRPC_CODES[err.code];
        }
        return String(err.name || "").replace(/([a-z])([A-Z])/g, "$1_$2").toUpperCase();
    }

    // The oneof cases set in msg, a message of the given type: [{oneof,
    // field}] for each oneof of the message (not nested ones).
    function oneofCases(schema, type, msg) {
        const out = [];
        if (!schema || !type || !msg || typeof msg !== "object") {
            return out;
        }
        for (const f of (schema.messageTypes || {})[type] || []) {
            if (!isOneOf(f)) {
                continue;
            }
            for (const c of f.oneOfFields || []) {
                const v = msg[c.protoName || c.name] !== undefined ? msg[c.protoName || c.name] : msg[c.name];
                if (v !== undefined && v !== null) {
                    out.push({oneof: f.protoName || f.name, field: c.protoName || c.name});
                    break;
                }
            }
        }
        return out;
    }

    // Keys under which a response holds errors, such as "errors",
    // "field_violations" or "invalid".
    const ERROR_KEY_RE = /error|violation|invalid|validation/i;

    // Says if an extraction's response path starts with a case of a oneof
    // (of msg, of the given type) other than the one set in msg: the value
    // is missing because another case came back.
    function inOtherOneofCase(schema, type, msg, ex) {
        if ((ex.from || "response") !== "response" || !ex.path || !msg || typeof msg !== "object") {
            return false;
        }
        const first = pathParts(ex.path)[0];
        for (const f of (schema.messageTypes || {})[type] || []) {
            if (!isOneOf(f)) {
                continue;
            }
            const cases = f.oneOfFields || [];
            if (cases.some(c => c.protoName === first || c.name === first)) {
                return !(msg[first] !== undefined && msg[first] !== null);
            }
        }
        return false;
    }

    // Field errors in a response: items of lists that look like {field,
    // reason, params} (or description / message / code instead of reason).
    // In a successful response only lists under an error-like key count (so
    // a list of changes with a "field" is not taken for errors); in an
    // error's details (inError) any such list does. Returns [{field,
    // reason, params, message}].
    function findViolations(value, inError) {
        const out = [];
        const seen = new Set();
        const walk = (v, depth, ctx) => {
            if (!v || typeof v !== "object" || depth > 8 || seen.has(v)) {
                return;
            }
            seen.add(v);
            if (Array.isArray(v)) {
                for (const it of v) {
                    if (ctx && it && typeof it === "object" && !Array.isArray(it) && typeof it.field === "string" &&
                        (it.reason !== undefined || it.description !== undefined || it.message !== undefined || it.code !== undefined)) {
                        out.push({
                            field: it.field,
                            reason: it.reason !== undefined ? String(it.reason) : it.code !== undefined ? String(it.code) : "",
                            params: it.params && typeof it.params === "object" ? it.params : null,
                            message: String(it.description || it.message || ""),
                        });
                    } else {
                        walk(it, depth + 1, ctx);
                    }
                }
                return;
            }
            Object.entries(v).forEach(([k, x]) => walk(x, depth + 1, ctx || ERROR_KEY_RE.test(k)));
        };
        walk(value, 0, !!inError);
        return out;
    }

    // One line describing a field error: "REASON · message (k=v, …)".
    function violationText(x) {
        const params = x.params ? Object.entries(x.params).map(([k, v]) => k + "=" + v).join(", ") : "";
        return [x.reason, x.message].filter(Boolean).join(" · ") + (params ? " (" + params + ")" : "");
    }

    // A list of field errors for a response view.
    function violationList(list) {
        return h("ul", {class: "violations"}, list.map(x => h("li", null,
            h("span", {class: "mono", text: x.field || "(request)"}), " ", h("span", {class: "muted", text: violationText(x)}))));
    }

    function setPath(obj, path, value) {
        const parts = path.split(".");
        let o = obj;
        for (let i = 0; i < parts.length - 1; i++) {
            if (o[parts[i]] === null || typeof o[parts[i]] !== "object" || Array.isArray(o[parts[i]])) {
                o[parts[i]] = {};
            }
            o = o[parts[i]];
        }
        o[parts[parts.length - 1]] = value;
    }

    // Finds the leaf that best matches one of the names: a whole-path match
    // first, then a last-segment match; shallower paths win.
    function matchLeaf(leaves, names, filter) {
        let best = null;
        let bestScore = Infinity;
        leaves.forEach(l => {
            if (filter && !filter(l)) {
                return;
            }
            const whole = norm(l.path);
            const last = norm(lastSeg(l.path));
            names.forEach((n, i) => {
                const score = whole === n ? i : last === n ? 100 + i : Infinity;
                const s = score + l.path.split(".").length / 10;
                if (s < bestScore) {
                    bestScore = s;
                    best = l;
                }
            });
        });
        return best;
    }

    // ----- building the options and the finish request -----

    function flowOrigin(f) {
        return f.authenticator === "device" ? window.location.origin : (f.origin || "https://localhost");
    }

    function originHost(origin) {
        try {
            return new URL(origin).hostname;
        } catch (e) {
            return "";
        }
    }

    // Reads a source: {from: "response", path} or {from: "value", value}.
    function readSource(src, msg) {
        return src.from === "value" ? src.value : getPath(msg, src.path);
    }

    // Builds the WebAuthn options from the begin response message.
    // leaves maps response paths to their schema leaves.
    function buildOptions(kind, f, msg, leaves) {
        const problems = [];
        const map = f.map || {};
        let opts = {};
        const whole = map.$whole;
        if (whole && whole.from) {
            let v = readSource(whole, msg);
            if (typeof v === "string") {
                try {
                    v = JSON.parse(v);
                } catch (e) {
                    problems.push("whole options: " + (whole.path || "the value") + " isn't JSON (" + e.message + ")");
                    v = null;
                }
            }
            if (v && typeof v === "object" && v.publicKey && typeof v.publicKey === "object") {
                v = v.publicKey; // a CredentialCreationOptions wrapper
            }
            if (v && typeof v === "object" && !Array.isArray(v)) {
                opts = JSON.parse(JSON.stringify(v));
            } else if (v !== null && v !== undefined) {
                problems.push("whole options: " + (whole.path || "the value") + " isn't a JSON object");
            } else if (whole.from === "response") {
                problems.push("whole options: the response has no " + whole.path);
            }
        }
        for (const def of OPTION_FIELDS[kind]) {
            const src = map[def.key];
            if (!src || !src.from) {
                continue;
            }
            let v = readSource(src, msg);
            if (isUnset(v) || v === "" || (Array.isArray(v) && v.length === 0 && !def.list)) {
                if (src.from === "response" && def.required) {
                    problems.push(def.label + ": the response has no " + src.path);
                }
                if (!def.list) {
                    continue;
                }
                v = [];
            }
            const leaf = src.from === "response" ? leaves.get(src.path) : null;
            const type = leaf ? leaf.type : "string";
            try {
                if (def.list) {
                    if (typeof v === "string") {
                        try {
                            v = JSON.parse(v);
                        } catch (e) {
                            v = [v];
                        }
                    }
                    if (!Array.isArray(v)) {
                        v = [v];
                    }
                    v = v.map(x => ({type: "public-key", id: toBinary(x && typeof x === "object" ? x.id : x, src.enc, type)}));
                } else if (def.binary) {
                    v = toBinary(v, src.enc, type);
                } else {
                    v = String(v);
                }
            } catch (e) {
                problems.push(def.label + ": " + e.message);
                continue;
            }
            setPath(opts, def.key, v);
        }

        const host = originHost(flowOrigin(f));
        if (kind === "register") {
            opts.rp = opts.rp && typeof opts.rp === "object" ? opts.rp : {};
            opts.rp.id = opts.rp.id || host;
            opts.rp.name = opts.rp.name || opts.rp.id;
            opts.user = opts.user && typeof opts.user === "object" ? opts.user : {};
            if (!opts.user.displayName && opts.user.name) {
                opts.user.displayName = opts.user.name;
            }
            if (!Array.isArray(opts.pubKeyCredParams) || !opts.pubKeyCredParams.length) {
                opts.pubKeyCredParams = [{type: "public-key", alg: -7}, {type: "public-key", alg: -257}];
            }
            opts.authenticatorSelection = opts.authenticatorSelection || {residentKey: "required", userVerification: "preferred"};
            opts.attestation = opts.attestation || "none";
            if (!opts.user.id) {
                problems.push("user.id is required");
            }
            if (!opts.user.name) {
                problems.push("user.name is required");
            }
        } else {
            opts.rpId = opts.rpId || host;
            opts.userVerification = opts.userVerification || "preferred";
        }
        if (!opts.challenge) {
            problems.push("challenge is required");
        }
        return {options: opts, problems: Array.from(new Set(problems))};
    }

    function partDef(kind, key) {
        return CREDENTIAL_PARTS[kind].find(p => p.key === key);
    }

    // Builds the finish request: the flow's request body with mapped fields
    // filled in. leaves maps request paths to their schema leaves.
    // Whether a string or key in v has a {{variable}}.
    function hasVariable(v) {
        if (typeof v === "string") {
            return v.search(VAR_RE) >= 0;
        }
        return !!v && typeof v === "object" && Object.entries(v).some(([k, x]) => hasVariable(k) || hasVariable(x));
    }

    function buildFinishRequest(kind, f, beginMsg, credential, leaves) {
        const data = JSON.parse(JSON.stringify(isUnset(f.finish.request && f.finish.request.data) ? {} : f.finish.request.data));
        const problems = [];
        for (const [path, src] of Object.entries(f.result || {})) {
            if (!src || !src.from) {
                continue;
            }
            const leaf = leaves.get(path);
            let v;
            if (src.from === "credential") {
                v = src.key === "$json" ? JSON.stringify(credential) : getPath(credential, src.key);
                if (isUnset(v)) {
                    problems.push(path + ": the passkey returned no " + src.key);
                    continue;
                }
                const part = partDef(kind, src.key);
                if (part && part.binary && leaf && leaf.type === "bytes" && typeof v === "string") {
                    v = bytesToB64(b64ToBytes(v));
                }
            } else {
                v = readSource(src, beginMsg);
                if (isUnset(v)) {
                    if (src.from === "response") {
                        problems.push(path + ": the begin response has no " + src.path);
                    }
                    continue;
                }
                // the variables in the request are filled in later, and the
                // server must not be able to ask for one
                if (src.from !== "value" && hasVariable(v)) {
                    problems.push(path + ": the begin response has a {{variable}} at " + src.path);
                    continue;
                }
            }
            if (leaf && leaf.isArray && !Array.isArray(v)) {
                v = [v];
            }
            setPath(data, path, v);
        }
        return {data: data, problems: problems};
    }

    // Guesses the mappings from field names, keeping ones already made.
    function guessMappings(kind, f, beginLeaves, finishLeaves, sample) {
        f.map = f.map || {};
        f.result = f.result || {};
        if (!f.map.$whole) {
            const strs = beginLeaves.filter(l => !l.isArray && (l.type === "string" || l.type === "google.protobuf.Struct"));
            let whole = matchLeaf(strs, WHOLE_NAMES);
            if (!whole && sample) {
                whole = strs.find(l => {
                    const v = getPath(sample, l.path);
                    return typeof v === "string" && /"challenge"\s*:/.test(v);
                }) || null;
            }
            if (whole) {
                f.map.$whole = {from: "response", path: whole.path};
            }
        }
        if (!f.map.$whole) {
            for (const def of OPTION_FIELDS[kind]) {
                if (f.map[def.key]) {
                    continue;
                }
                const l = matchLeaf(beginLeaves, def.names, x => !!def.list === x.isArray);
                if (l) {
                    f.map[def.key] = {from: "response", path: l.path, enc: "auto"};
                }
            }
        }
        const used = new Set(Object.keys(f.result));
        const credUsed = new Set(Object.values(f.result).filter(s => s && s.from === "credential").map(s => s.key));
        for (const part of CREDENTIAL_PARTS[kind]) {
            if (credUsed.has(part.key)) {
                continue;
            }
            const l = matchLeaf(finishLeaves, part.names, x => !used.has(x.path) && !!part.list === x.isArray &&
                (part.key !== "$json" || x.type === "string"));
            if (l) {
                f.result[l.path] = {from: "credential", key: part.key};
                used.add(l.path);
            }
        }
        // carry values such as a session ID over from the begin response
        for (const l of finishLeaves) {
            if (used.has(l.path)) {
                continue;
            }
            const same = beginLeaves.find(b => norm(lastSeg(b.path)) === norm(lastSeg(l.path)) && b.isArray === l.isArray);
            if (same) {
                f.result[l.path] = {from: "response", path: same.path};
                used.add(l.path);
            }
        }
    }

    // Guesses whether a method begins a registration or a login.
    function guessKind(method, sample) {
        if (/regist|enrol|signup|create|attest/i.test(method)) {
            return "register";
        }
        if (/login|signin|logon|auth|assert/i.test(method)) {
            return "login";
        }
        const text = JSON.stringify(sample || {});
        return /user_?id|pubKeyCredParams|excludeCredentials|"user"/i.test(text) ? "register" : "login";
    }

    // Guesses the finish method for a begin method.
    function guessFinish(svc, method) {
        const names = (services[svc] || []).map(m => m.name).filter(n => n !== method);
        const rest = method.replace(/^(Begin|Start|Init|Initiate|Request|Get|Create|Generate)/, "");
        const finishRe = /^(Finish|Complete|Verify|End|Validate|Confirm|Submit)/;
        return names.find(n => finishRe.test(n) && n.replace(finishRe, "") === rest) ||
            names.find(n => finishRe.test(n) && n.toLowerCase().includes(rest.toLowerCase())) ||
            names.find(n => /finish/i.test(n)) || "";
    }

    function looksLikePasskeyOptions(msg) {
        let found = false;
        const walk = (v, depth) => {
            if (found || depth > 4 || v === null) {
                return;
            }
            if (typeof v === "string") {
                found = v.length < 100000 && /^\s*\{/.test(v) && /"challenge"\s*:/.test(v);
            } else if (typeof v === "object") {
                for (const [k, x] of Object.entries(v)) {
                    if (norm(k).includes("challenge")) {
                        found = true;
                        return;
                    }
                    walk(x, depth + 1);
                }
            }
        };
        walk(msg, 0);
        return found;
    }

    // ----- calling the RPCs -----

    // Copies a JSON value without the queries of web addresses in it: of those
    // with a signature or another credential, or of all. Like
    // reqvars.HideQueries.
    const URL_QUERY_RE = /\bhttps?:(?:\\?\/){2}(?:[^\s"<>?#\\]|\\\/)+\?(?:[^\s"<>#\\]|\\\/|\\u00(?:26|27|3d|2b|25|2f|3f))+/gi;
    const SIGNED_RE = /(?:^|[&;])(?:[^=&;]*(?:signature|credential|token|secret|passw)[^=&;]*|sig|key|api_?key|auth)=(?:[^&;{]|\{[^{])/i;
    const isSigned = query => SIGNED_RE.test(query.replace(/\\u0026/g, "&").replace(/\\u003d/gi, "="));
    function hideQueries(v, all) {
        if (typeof v === "string") {
            return v.replace(URL_QUERY_RE, u => {
                const at = u.indexOf("?");
                return all || isSigned(u.slice(at + 1)) ? u.slice(0, at) + "?…" : u;
            });
        }
        if (Array.isArray(v)) {
            return v.map(x => hideQueries(x, all));
        }
        if (v && typeof v === "object") {
            const out = {};
            Object.keys(v).forEach(k => {
                out[hideQueries(k, all)] = hideQueries(v[k], all);
            });
            return out;
        }
        return v;
    }

    // The same for the address of an upload step, which can start with a
    // variable. Like reqvars.HideQuery.
    const queryStart = address => address.includes("?") ? address.indexOf("?") : address.indexOf("&");
    function hideQuery(address) {
        const at = queryStart(address);
        return at >= 0 && isSigned(address.slice(at + 1)) ? address.slice(0, at + 1) + "…" : address;
    }

    // Names of headers that are likely to hold a credential. Like
    // reqvars.Sensitive.
    const CREDENTIAL_RE = /auth|token|secret|passw|pwd|key|cookie|session|credential|jwt|signature|bearer|(^|[^a-z])(pass|pin)([^a-z]|$)/i;

    // Calls one of a flow's RPCs with the given request body, sending the
    // method's inherited metadata plus the flow's own headers. Adds the call
    // to history. Returns {message} or {error}.
    // runVars: the variables of the RPC flow run making the call, if any.
    // uploads: whether that flow uploads files.
    async function callFlowRPC(call, data, runVars, uploads) {
        const problem = await settingsForSending();
        if (problem) {
            return {error: problem, raw: null, sent: data, missing: new Set()};
        }
        const req = call.request || {};
        const own = (req.metadata || []).map(m => ({name: m.name, value: m.value, enabled: m.enabled !== false}));
        const vars = resolveVars(runVars);
        const missing = new Set();
        const context = historyContext(isUnset(data) ? {} : data);
        data = substitute(isUnset(data) ? {} : data, vars, missing);
        const metadata = substituteMetadata(flattenMetadata(resolveMetadata(chainFor(call.service, call.method).concat([{key: "request", rows: own}])))
            .map(m => ({name: m.name, value: m.value})), vars, missing);
        const sent = {timeout_seconds: req.timeout_secs, metadata: metadata, data: JSON.parse(JSON.stringify(data))};
        const historyItem = {
            request: uploads ? hideQueries(sent, true) : sent,
            ownMetadata: (req.metadata || []).slice(),
            service: call.service,
            method: call.method,
            startTime: new Date().toISOString(),
        };
        Object.assign(historyItem, context);
        const start = performance.now();
        let resp;
        try {
            resp = (await api(invokeURI + "/" + call.service + "." + call.method, {
                method: "POST",
                body: {timeout_seconds: req.timeout_secs || 0, metadata: metadata, data: [data]},
            })) || {};
        } catch (e) {
            addHistory(Object.assign(historyItem, {durationMS: performance.now() - start, failureStatus: e.status ? "HTTP " + e.status : "network error"}));
            return {error: e.message, raw: null, sent: data, missing: missing};
        }
        addHistory(Object.assign(historyItem, {durationMS: performance.now() - start, responseData: historyResponseData(resp)}));
        if (resp.error) {
            return {error: resp.error.name + ": " + resp.error.message, code: grpcCodeName(resp.error), raw: resp, sent: data, missing: missing};
        }
        const msgs = (resp.responses || []).filter(m => !m.isError);
        if (!msgs.length) {
            return {error: "The server sent no response message.", raw: resp, sent: data, missing: missing};
        }
        return {message: msgs[0].message, raw: resp, sent: data, missing: missing};
    }

    // ----- device passkeys (navigator.credentials) -----

    // Says why this browser can't use a device passkey for rpId, or "".
    function deviceProblem(rpId) {
        const host = window.location.hostname;
        if (!window.PublicKeyCredential || !navigator.credentials) {
            return "This browser doesn't support passkeys.";
        }
        if (/^[\d.]+$/.test(host) || host.includes(":")) {
            return "Browsers don't allow passkeys on an IP address. Open grpcui at " + window.location.protocol + "//localhost" +
                (window.location.port ? ":" + window.location.port : "") + " instead.";
        }
        if (rpId && rpId !== host && !host.endsWith("." + rpId)) {
            return "A device passkey for " + rpId + " only works on that site, and this page is on " + host +
                ". Use grpcui's passkeys instead, or have the server use " + host + " as its relying party ID.";
        }
        return "";
    }

    function credentialToJSON(cred) {
        if (typeof cred.toJSON === "function") {
            try {
                return cred.toJSON();
            } catch (e) {
                // build it by hand below
            }
        }
        const r = cred.response;
        const out = {
            id: cred.id,
            rawId: bytesToB64url(cred.rawId),
            type: cred.type,
            response: {clientDataJSON: bytesToB64url(r.clientDataJSON)},
            clientExtensionResults: typeof cred.getClientExtensionResults === "function" ? cred.getClientExtensionResults() : {},
        };
        if (cred.authenticatorAttachment) {
            out.authenticatorAttachment = cred.authenticatorAttachment;
        }
        if (r.attestationObject) {
            out.response.attestationObject = bytesToB64url(r.attestationObject);
            if (typeof r.getTransports === "function") {
                out.response.transports = r.getTransports();
            }
            if (typeof r.getAuthenticatorData === "function") {
                out.response.authenticatorData = bytesToB64url(r.getAuthenticatorData());
            }
            if (typeof r.getPublicKey === "function" && r.getPublicKey()) {
                out.response.publicKey = bytesToB64url(r.getPublicKey());
            }
            if (typeof r.getPublicKeyAlgorithm === "function") {
                out.response.publicKeyAlgorithm = r.getPublicKeyAlgorithm();
            }
        } else {
            out.response.authenticatorData = bytesToB64url(r.authenticatorData);
            out.response.signature = bytesToB64url(r.signature);
            if (r.userHandle && r.userHandle.byteLength) {
                out.response.userHandle = bytesToB64url(r.userHandle);
            }
        }
        return out;
    }

    async function deviceCreate(options) {
        const o = JSON.parse(JSON.stringify(options));
        o.challenge = b64ToBytes(o.challenge);
        o.user.id = b64ToBytes(o.user.id);
        (o.excludeCredentials || []).forEach(d => d.id = b64ToBytes(d.id));
        delete o.hints;
        return credentialToJSON(await navigator.credentials.create({publicKey: o}));
    }

    async function deviceGet(options) {
        const o = JSON.parse(JSON.stringify(options));
        o.challenge = b64ToBytes(o.challenge);
        (o.allowCredentials || []).forEach(d => d.id = b64ToBytes(d.id));
        delete o.hints;
        return credentialToJSON(await navigator.credentials.get({publicKey: o}));
    }

    // ----- loading -----

    async function reloadPasskeys() {
        if (!passkeysAvailable()) {
            return;
        }
        const [f, p] = await Promise.all([storageAPI("/flows"), storageAPI("/passkeys")]);
        flows = (f && f.items) || [];
        passkeys = (p && p.items) || [];
        if (passkeyView) {
            renderPasskeySheet();
        }
    }

    const flowStore = {
        save(item) {
            const body = {name: item.name, kind: item.kind, flow: item.flow};
            return item.id
                ? storageAPI("/flows/" + encodeURIComponent(item.id), {method: "PUT", body: body})
                : storageAPI("/flows", {method: "POST", body: body});
        },
        remove(id) {
            return storageAPI("/flows/" + encodeURIComponent(id), {method: "DELETE"});
        },
    };

    // ----- running a flow -----

    // Asks which of several passkeys should sign. Resolves to one or null.
    function choosePasskey(cands) {
        let chosen = cands[0];
        const radios = cands.map((p, i) => {
            const r = h("input", {type: "radio", name: "gu-pk-choice", checked: i === 0});
            r.addEventListener("change", () => chosen = p);
            return h("label", {class: "dlg-choice"}, r, h("span", null, p.userName || "(no name)", " ",
                h("span", {class: "muted mono", text: shortID(p.credentialId)}),
                p.lastUsedAt ? h("span", {class: "muted", text: " · used " + formatTime(p.lastUsedAt)}) : null));
        });
        return openFormDialog({
            title: "Which passkey should sign in?",
            description: plural(cands.length, "passkey") + " for " + cands[0].rpId + " can answer this challenge.",
            body: [h("div", {class: "dlg-choices", role: "radiogroup"}, radios)],
            submitLabel: "Sign in",
            onSubmit: () => true,
        }).then(ok => ok ? chosen : null);
    }

    function stepRow(title) {
        const status = h("span", {class: "pk-step-icon"}, icon("dot", 16));
        const detail = h("div", {class: "pk-step-detail muted text-sm"});
        const body = h("div", {class: "pk-step-json"});
        const row = h("li", {class: "pk-step"},
            status,
            h("div", {class: "pk-step-main"}, h("div", {class: "pk-step-title", text: title}), detail, body));
        return {
            el: row,
            set(state, text, json, jsonLabel) {
                row.dataset.state = state;
                status.replaceChildren(icon({running: "loader", done: "check-circle", failed: "alert", skipped: "dot", pending: "dot", branched: "flow", waiting: "pencil"}[state] || "dot",
                    16, state === "running" ? "spin" : ""));
                detail.textContent = text || "";
                body.replaceChildren();
                if (json !== undefined) {
                    body.appendChild(h("details", {open: state === "failed"},
                        h("summary", {text: jsonLabel || "Details"}), codeBlock(json)));
                }
            },
            add(label, json) {
                body.appendChild(h("details", null, h("summary", {text: label}), codeBlock(json)));
            },
        };
    }

    async function runFlow(item) {
        if (!passkeysAvailable()) {
            toast("Passkey flows need grpcui's database", {variant: "error"});
            return;
        }
        const f = item.flow;
        const kind = item.kind;
        const steps = passkeySteps(item);

        const closeBtn = h("button", {type: "button", class: "btn btn-outline btn-sm"}, "Close");
        const editBtn = h("button", {type: "button", class: "btn btn-ghost btn-sm"}, icon("pencil", 14), "Edit flow");
        const againBtn = h("button", {type: "button", class: "btn btn-primary btn-sm", disabled: true}, icon("play", 14), "Run again");
        const summary = h("div", {class: "pk-run-summary"});
        const dlg = h("dialog", {class: "dialog dialog-wide", "aria-label": "Run " + item.name},
            h("h2", {class: "dialog-title"}, item.name, " ", h("span", {class: "badge badge-secondary", text: flowKindLabel(kind)})),
            h("p", {class: "dialog-desc", text: (f.authenticator === "device" ? "This device's passkey" : "grpcui's passkey") +
                " · origin " + flowOrigin(f)}),
            h("ol", {class: "pk-steps"}, Object.values(steps).map(s => s.el)),
            summary,
            h("div", {class: "dialog-actions"}, editBtn, h("div", {class: "gu-spacer"}), closeBtn, againBtn));
        closeBtn.addEventListener("click", () => dlg.close());
        againBtn.addEventListener("click", () => {
            dlg.close();
            runFlow(item);
        });
        editBtn.addEventListener("click", () => {
            dlg.close();
            openFlowEditor(item);
        });
        dlg.addEventListener("close", () => dlg.remove());
        ROOT.appendChild(dlg);
        dlg.showModal();

        const res = await executePasskeyFlow(item, steps);
        summary.replaceChildren(res.ok
            ? h("div", {class: "alert alert-success", role: "status"}, icon("check-circle", 16),
                h("div", {class: "alert-body"}, h("div", {class: "alert-title", text: kind === "register" ? "Passkey created" : "Signed in"})))
            : alertBox("destructive", "The flow stopped", res.error));
        againBtn.disabled = false;
    }

    // The step rows of a passkey flow run.
    function passkeySteps(item) {
        const f = item.flow;
        const steps = {
            begin: stepRow("Begin · " + f.begin.service + "/" + f.begin.method),
            sign: stepRow(item.kind === "register" ? "Create passkey" : "Sign the challenge"),
            finish: stepRow("Finish · " + f.finish.service + "/" + f.finish.method),
        };
        if (item.kind === "register") {
            steps.save = stepRow("Keep passkey");
        }
        Object.values(steps).forEach(s => s.set("pending", ""));
        return steps;
    }

    // Does the work of executePasskeyFlow, setting out.failure (a message)
    // or out.finish (the finish response).
    async function runPasskeyFlowSteps(item, steps, out) {
        const f = item.flow;
        const kind = item.kind;
        const fail = (step, text, json, code) => {
            step.set("failed", text, json, "What happened");
            out.failure = text;
            if (code) {
                out.code = code;
            }
        };
        let created = null; // a passkey made by this run, until the server accepts it
        try {
            // 1. begin
            steps.begin.set("running", "Calling the server…");
            const beginReq = f.begin.request || {};
            const begin = await callFlowRPC(f.begin, isUnset(beginReq.data) ? {} : beginReq.data, out.runVars, out.uploads);
            if (begin.error) {
                fail(steps.begin, begin.error, begin.raw || undefined, begin.code);
                return;
            }
            steps.begin.set("done", "Got the challenge", begin.message, "Response");

            // 2. options
            const beginSchema = await methodSchema(f.begin.service, f.begin.method);
            const leaves = new Map(schemaLeaves(beginSchema, beginSchema.responseType, true).map(l => [l.path, l]));
            const built = buildOptions(kind, f, begin.message, leaves);
            if (built.problems.length) {
                // the begin response may be another case of a oneof (such
                // as validation errors) instead of the challenge: report it,
                // so a branch can match its fields
                out.message = begin.message;
                out.raw = begin.raw;
                out.method = f.begin;
                fail(steps.sign, "Couldn't build the passkey options: " + built.problems.join("; "), built.options);
                return;
            }
            const options = built.options;
            const origin = flowOrigin(f);
            const rpId = kind === "register" ? options.rp.id : options.rpId;
            steps.sign.set("running", f.authenticator === "device" ? "Waiting for your passkey…" : "Signing…");

            // 3. create or sign
            let credential;
            let usedPasskey = null;
            if (f.authenticator === "device") {
                const problem = deviceProblem(rpId);
                if (problem) {
                    fail(steps.sign, problem, options);
                    return;
                }
                try {
                    credential = kind === "register" ? await deviceCreate(options) : await deviceGet(options);
                } catch (e) {
                    fail(steps.sign, (e.name ? e.name + ": " : "") + e.message, options,
                        e.name === "NotAllowedError" || e.name === "AbortError" ? "CANCELLED" : "");
                    return;
                }
                if (kind === "register") {
                    created = await storageAPI("/passkeys", {
                        method: "POST",
                        body: {
                            rpId: rpId, origin: origin, credentialId: credential.id, userId: options.user.id,
                            userName: options.user.name, displayName: options.user.displayName || "",
                            publicKey: (credential.response && credential.response.publicKey) || "",
                        },
                    });
                }
            } else if (kind === "register") {
                try {
                    const res = await storageAPI("/passkeys/create", {method: "POST", body: {options: options, origin: origin}});
                    created = res.passkey;
                    credential = res.credential;
                } catch (e) {
                    fail(steps.sign, e.message, options);
                    return;
                }
            } else {
                await reloadPasskeys();
                const allow = (options.allowCredentials || []).map(d => bytesToB64url(b64ToBytes(d.id)));
                const cands = passkeys.filter(p => p.kind === "virtual" && p.status === "confirmed" && p.rpId === rpId &&
                    (!allow.length || allow.includes(p.credentialId)))
                    .sort((a, b) => String(b.lastUsedAt || b.createdAt).localeCompare(String(a.lastUsedAt || a.createdAt)));
                if (!cands.length) {
                    fail(steps.sign, allow.length
                        ? "None of grpcui's passkeys for " + rpId + " is in the server's allowCredentials. Run a registration flow for this user first."
                        : "grpcui has no passkeys for " + rpId + ". Run a registration flow first.", options);
                    return;
                }
                usedPasskey = cands.length === 1 ? cands[0] : await choosePasskey(cands);
                if (!usedPasskey) {
                    fail(steps.sign, "No passkey was chosen.", undefined, "CANCELLED");
                    return;
                }
                try {
                    const res = await storageAPI("/passkeys/sign", {method: "POST", body: {options: options, origin: origin, id: usedPasskey.id}});
                    usedPasskey = res.passkey;
                    credential = res.credential;
                } catch (e) {
                    fail(steps.sign, e.message, options);
                    return;
                }
            }
            const who = created || usedPasskey;
            steps.sign.set("done", who
                ? (who.userName || "passkey") + " · " + who.rpId + " · ID " + shortID(who.credentialId) + (usedPasskey ? " · sign count " + usedPasskey.signCount : "")
                : "Done", credential, "Credential");
            steps.sign.add("Options sent to the passkey", options);

            // 4. finish
            const finishSchema = await methodSchema(f.finish.service, f.finish.method);
            const fLeaves = new Map(schemaLeaves(finishSchema, finishSchema.requestType, false).map(l => [l.path, l]));
            const req = buildFinishRequest(kind, f, begin.message, credential, fLeaves);
            if (req.problems.length) {
                fail(steps.finish, req.problems.join("; "), req.data);
                return;
            }
            steps.finish.set("running", "Calling the server…");
            const finish = await callFlowRPC(f.finish, req.data, out.runVars, out.uploads);
            if (finish.error) {
                out.raw = finish.raw;
                fail(steps.finish, finish.error, finish.raw || req.data, finish.code);
                steps.finish.add("Request", req.data);
                return;
            }
            steps.finish.set("done", kind === "register" ? "The server accepted the passkey" : "The server accepted the signature", finish.message, "Response");
            steps.finish.add("Request", req.data);

            // 5. keep
            if (created) {
                await storageAPI("/passkeys/" + encodeURIComponent(created.id) + "/confirm", {method: "POST"});
                steps.save.set("done", "Saved " + (created.userName || "the passkey") + " for " + created.rpId);
                created = null;
            }
            out.finish = {message: finish.message, raw: finish.raw, beginMessage: begin.message};
        } catch (e) {
            if (debug) {
                console.trace(e);
            }
            out.failure = e.message || String(e);
        } finally {
            if (created) {
                // the server didn't accept it, so don't keep it
                try {
                    await storageAPI("/passkeys/" + encodeURIComponent(created.id), {method: "DELETE"});
                    steps.save.set("skipped", "Removed the passkey the server didn't accept");
                } catch (e) {
                    steps.save.set("failed", "Couldn't remove the unaccepted passkey: " + e.message);
                }
            }
            Object.values(steps).forEach(s => s.el.dataset.state === "pending" && s.set("skipped", "Not run"));
            reloadPasskeys().catch(() => {});
        }
    }

    // Runs a passkey flow, showing progress in steps (from passkeySteps).
    // Returns {ok: true, message, raw} with the finish response, or
    // {ok: false, error}.
    async function executePasskeyFlow(item, steps, runVars, uploads) {
        const out = {failure: null, finish: null, runVars: runVars, uploads: uploads};
        if (uploads) {
            const hide = v => hideQueries(v, true);
            steps = Object.fromEntries(Object.entries(steps).map(([k, s]) => [k, {
                el: s.el, add: (label, json) => s.add(label, hide(json)), set: (state, text, json, label) => s.set(state, hide(text), hide(json), label),
            }]));
        }
        await runPasskeyFlowSteps(item, steps, out);
        return out.finish && !out.failure ? Object.assign({ok: true}, out.finish)
            : {ok: false, error: out.failure || "The flow stopped.", code: out.code || "", message: out.message, raw: out.raw, method: out.method};
    }

    // ----- the flow editor -----

    function methodOptions(selected) {
        const out = [h("option", {value: "", text: "Choose a method…"})];
        for (const svc of serviceNames) {
            const group = h("optgroup", {label: svc});
            for (const m of services[svc]) {
                const v = svc + "/" + m.name;
                group.appendChild(h("option", {value: v, text: m.name, selected: v === selected}));
            }
            out.push(group);
        }
        return out;
    }

    function splitMethod(v) {
        const i = v.lastIndexOf("/");
        return i < 0 ? {service: "", method: ""} : {service: v.slice(0, i), method: v.slice(i + 1)};
    }

    function jsonArea(value, rows) {
        const ta = h("textarea", {class: "input input-sm code-input pk-json", rows: String(rows || 3), spellcheck: "false"});
        ta.value = JSON.stringify(isUnset(value) ? {} : value, null, 2);
        return ta;
    }

    function parseArea(ta, what) {
        try {
            const v = JSON.parse(ta.value.trim() || "{}");
            if (v === null || typeof v !== "object" || Array.isArray(v)) {
                throw new Error("must be a JSON object");
            }
            markValid(ta);
            return v;
        } catch (e) {
            markInvalid(ta, e.message);
            throw new Error(what + ": " + e.message);
        }
    }

    // A source select. choices: [{value, label, group}]. value encodes the
    // source: "" (none), "=" (fixed value), "r:path", "c:key".
    function sourceSelect(choices, current, noneLabel) {
        const sel = h("select", {class: "select input-sm"});
        sel.appendChild(h("option", {value: "", text: noneLabel}));
        sel.appendChild(h("option", {value: "=", text: "Fixed value…"}));
        const groups = new Map();
        for (const c of choices) {
            if (!groups.has(c.group)) {
                groups.set(c.group, h("optgroup", {label: c.group}));
                sel.appendChild(groups.get(c.group));
            }
            groups.get(c.group).appendChild(h("option", {value: c.value, text: c.label}));
        }
        sel.value = current;
        if (sel.value !== current) {
            // a field the schema no longer has: keep it visible
            sel.appendChild(h("option", {value: current, text: current.slice(2) + " (missing)"}));
            sel.value = current;
        }
        return sel;
    }

    function srcValue(src) {
        if (!src || !src.from) {
            return "";
        }
        return src.from === "value" ? "=" : src.from === "credential" ? "c:" + src.key : "r:" + src.path;
    }

    function srcFromValue(v, prev) {
        if (!v) {
            return null;
        }
        if (v === "=") {
            return {from: "value", value: prev && prev.from === "value" ? prev.value : ""};
        }
        if (v.startsWith("c:")) {
            return {from: "credential", key: v.slice(2)};
        }
        return {from: "response", path: v.slice(2), enc: prev && prev.enc};
    }

    // Opens the editor for a new flow (item without id) or a saved one.
    // sample is a begin response message to preview with, if there is one.
    async function openFlowEditor(item, sample) {
        item = JSON.parse(JSON.stringify(item));
        const f = item.flow;
        f.begin = f.begin || {service: "", method: "", request: {data: {}}};
        f.finish = f.finish || {service: "", method: "", request: {data: {}}};
        f.map = f.map || {};
        f.result = f.result || {};
        f.authenticator = f.authenticator || "virtual";
        f.origin = f.origin || "https://localhost";
        let kind = item.kind || "login";
        let beginSchema = null;
        let finishSchema = null;
        let beginLeaves = [];
        let finishLeaves = [];

        const nameF = dialogField("Name", {value: item.name || "", placeholder: "Sign in as alice"});
        const kindSeg = h("div", {class: "segmented", role: "group", "aria-label": "Kind"});
        const kindBtns = ["register", "login"].map(k => {
            const b = h("button", {type: "button", "aria-pressed": String(k === kind)}, flowKindLabel(k));
            b.addEventListener("click", () => {
                kind = k;
                kindBtns.forEach(x => x.setAttribute("aria-pressed", String(x === b)));
                renderMaps();
            });
            kindSeg.appendChild(b);
            return b;
        });
        const authSel = h("select", {class: "select input-sm"},
            h("option", {value: "virtual", text: "grpcui's passkey (works for any site)"}),
            h("option", {value: "device", text: "This device's passkey (Touch ID, security key)"}));
        authSel.value = f.authenticator;
        const originInput = h("input", {type: "text", class: "input input-sm mono", value: f.origin, autocomplete: "off", spellcheck: "false"});
        const originField = h("label", {class: "dlg-field"}, h("span", {class: "dlg-label", text: "Origin"}), originInput,
            h("span", {class: "dlg-hint", text: "Written into clientDataJSON; the server must accept it. rp.id defaults to its host."}));
        const deviceNote = h("p", {class: "dlg-hint"});
        const updateAuth = () => {
            f.authenticator = authSel.value;
            originField.hidden = f.authenticator === "device";
            const p = f.authenticator === "device" ? deviceProblem("") : "";
            deviceNote.textContent = f.authenticator === "device"
                ? (p || "Uses origin " + window.location.origin + ". It only works when the server's relying party ID is " + window.location.hostname + ".")
                : "";
            deviceNote.hidden = !deviceNote.textContent;
            renderPreview();
        };
        authSel.addEventListener("change", updateAuth);
        originInput.addEventListener("input", () => {
            f.origin = originInput.value.trim();
            renderPreview();
        });

        const beginSel = h("select", {class: "select input-sm"}, methodOptions(f.begin.service ? f.begin.service + "/" + f.begin.method : ""));
        const finishSel = h("select", {class: "select input-sm"}, methodOptions(f.finish.service ? f.finish.service + "/" + f.finish.method : ""));
        const beginBody = jsonArea(f.begin.request && f.begin.request.data, 3);
        const finishBody = jsonArea(f.finish.request && f.finish.request.data, 2);
        const sampleBtn = h("button", {type: "button", class: "btn btn-outline btn-xs"}, icon("play", 12), "Call Begin for a preview");
        const optionsTable = h("div", {class: "pk-map"});
        const resultTable = h("div", {class: "pk-map"});
        const preview = h("div", {class: "pk-preview"});

        function section(n, title, desc, ...children) {
            return h("div", {class: "pk-section"},
                h("div", {class: "pk-section-head"}, h("span", {class: "pk-num", text: String(n)}),
                    h("div", null, h("div", {class: "pk-section-title", text: title}), desc ? h("div", {class: "dlg-hint", text: desc}) : null)),
                ...children);
        }

        async function loadBegin(guess) {
            const m = splitMethod(beginSel.value);
            f.begin.service = m.service;
            f.begin.method = m.method;
            beginSchema = null;
            beginLeaves = [];
            if (m.method) {
                try {
                    beginSchema = await methodSchema(m.service, m.method);
                    beginLeaves = schemaLeaves(beginSchema, beginSchema.responseType, true);
                } catch (e) {
                    toast("Couldn't load " + m.method, {variant: "error", description: e.message});
                }
            }
            if (guess && m.method) {
                if (!item.id && !f.finish.method) {
                    const fin = guessFinish(m.service, m.method);
                    if (fin) {
                        finishSel.value = m.service + "/" + fin;
                        await loadFinish(false);
                    }
                }
                guessMappings(kind, f, beginLeaves, finishLeaves, sample);
            }
            renderMaps();
        }

        async function loadFinish(guess) {
            const m = splitMethod(finishSel.value);
            f.finish.service = m.service;
            f.finish.method = m.method;
            finishSchema = null;
            finishLeaves = [];
            if (m.method) {
                try {
                    finishSchema = await methodSchema(m.service, m.method);
                    finishLeaves = schemaLeaves(finishSchema, finishSchema.requestType, false);
                } catch (e) {
                    toast("Couldn't load " + m.method, {variant: "error", description: e.message});
                }
            }
            if (guess) {
                guessMappings(kind, f, beginLeaves, finishLeaves, sample);
            }
            renderMaps();
        }

        beginSel.addEventListener("change", () => {
            sample = null;
            loadBegin(true);
        });
        finishSel.addEventListener("change", () => loadFinish(true));
        sampleBtn.addEventListener("click", async () => {
            let data;
            try {
                data = parseArea(beginBody, "Begin request");
            } catch (e) {
                return;
            }
            if (!f.begin.method) {
                return;
            }
            sampleBtn.disabled = true;
            const res = await callFlowRPC({service: f.begin.service, method: f.begin.method, request: Object.assign({}, f.begin.request, {data: data})}, data);
            sampleBtn.disabled = false;
            if (res.error) {
                toast("Begin failed", {variant: "error", description: res.error});
                return;
            }
            sample = res.message;
            guessMappings(kind, f, beginLeaves, finishLeaves, sample);
            renderMaps();
        });

        function binaryEncSelect(src) {
            const sel = h("select", {class: "select input-sm pk-enc", "aria-label": "Encoding", "data-tooltip": "How to read the value as bytes"},
                h("option", {value: "auto", text: "Auto"}), h("option", {value: "base64", text: "Base64"}),
                h("option", {value: "text", text: "Text"}), h("option", {value: "hex", text: "Hex"}));
            sel.value = src.enc || "auto";
            sel.addEventListener("change", () => {
                src.enc = sel.value;
                renderPreview();
            });
            return sel;
        }

        function mapRow(label, required, hint, sel, extra) {
            return h("div", {class: "pk-map-row"},
                h("div", {class: "pk-map-label"}, h("span", {class: "mono", text: label}), required ? h("span", {class: "required", text: "*"}) : null,
                    hint ? h("div", {class: "dlg-hint", text: hint}) : null),
                h("div", {class: "pk-map-src"}, sel, extra));
        }

        function renderMaps() {
            // options ← begin response
            const respChoices = beginLeaves.map(l => ({value: "r:" + l.path, label: leafLabel(l), group: "Begin response"}));
            const rows = [];
            const wholeChoices = respChoices.filter(c => {
                const l = beginLeaves.find(x => "r:" + x.path === c.value);
                return l && !l.isArray && (l.type === "string" || l.type === "google.protobuf.Struct");
            });
            const wholeSel = sourceSelect(wholeChoices, srcValue(f.map.$whole), "Not used");
            wholeSel.querySelector('option[value="="]').remove();
            wholeSel.addEventListener("change", () => {
                f.map.$whole = srcFromValue(wholeSel.value, f.map.$whole);
                renderMaps();
            });
            rows.push(mapRow("whole options (JSON)", false, "For servers that send all the options as one JSON field. Fields below override it.", wholeSel));
            for (const def of OPTION_FIELDS[kind]) {
                const src = f.map[def.key];
                const sel = sourceSelect(respChoices, srcValue(src), f.map.$whole ? "From whole options" : (def.hint ? "Default" : "Not mapped"));
                sel.addEventListener("change", () => {
                    f.map[def.key] = srcFromValue(sel.value, f.map[def.key]);
                    renderMaps();
                });
                const extra = [];
                if (src && src.from === "value") {
                    const input = h("input", {type: "text", class: "input input-sm mono", value: src.value || "", placeholder: def.binary ? "base64url or text" : "", autocomplete: "off", spellcheck: "false"});
                    input.addEventListener("input", () => {
                        src.value = input.value;
                        renderPreview();
                    });
                    extra.push(input);
                }
                if (src && src.from && def.binary) {
                    extra.push(binaryEncSelect(src));
                }
                rows.push(mapRow(def.label, def.required && !f.map.$whole, def.hint, sel, extra));
            }
            optionsTable.replaceChildren(...rows);

            // finish request ← credential / begin response
            const credChoices = CREDENTIAL_PARTS[kind].map(p => ({value: "c:" + p.key, label: p.label, group: "Passkey result"}));
            const choices = credChoices.concat(respChoices);
            const fRows = [];
            if (!finishLeaves.length) {
                fRows.push(h("p", {class: "muted text-sm", text: f.finish.method ? "This method's request has no fields." : "Choose the finish method."}));
            }
            for (const l of finishLeaves) {
                const src = f.result[l.path];
                const sel = sourceSelect(choices, srcValue(src), "Leave as in the request body");
                sel.addEventListener("change", () => {
                    f.result[l.path] = srcFromValue(sel.value, f.result[l.path]);
                    if (!f.result[l.path]) {
                        delete f.result[l.path];
                    }
                    renderMaps();
                });
                const extra = [];
                if (src && src.from === "value") {
                    const input = h("input", {type: "text", class: "input input-sm mono", value: src.value || "", autocomplete: "off", spellcheck: "false"});
                    input.addEventListener("input", () => src.value = input.value);
                    extra.push(input);
                }
                fRows.push(mapRow(leafLabel(l), false, null, sel, extra));
            }
            resultTable.replaceChildren(...fRows);
            renderPreview();
        }

        function renderPreview() {
            if (!sample) {
                preview.replaceChildren(h("div", {class: "notice"},
                    h("span", {class: "muted text-sm", text: f.begin.method ? "No begin response to preview with yet." : "Choose the begin method."}),
                    h("div", {class: "gu-spacer"}), f.begin.method ? sampleBtn : null));
                return;
            }
            const leaves = new Map(beginLeaves.map(l => [l.path, l]));
            const built = buildOptions(kind, f, sample, leaves);
            preview.replaceChildren(
                h("div", {class: "pk-preview-head"}, h("span", {class: "dlg-label", text: "Options the passkey will get, from the last begin response"}),
                    h("div", {class: "gu-spacer"}), sampleBtn),
                ...(built.problems.length ? [alertBox("warning", "Not ready yet", built.problems.join("; "))] : []),
                codeBlock(built.options));
        }

        const form = [
            nameF.el,
            h("div", {class: "pk-row"},
                h("div", {class: "dlg-field"}, h("span", {class: "dlg-label", text: "What it does"}), kindSeg),
                h("label", {class: "dlg-field", style: {flex: "1"}}, h("span", {class: "dlg-label", text: "Passkey"}), authSel)),
            originField,
            deviceNote,
            section(1, "Begin", "Called first. Its response holds the challenge.",
                h("label", {class: "dlg-field"}, h("span", {class: "dlg-label", text: "Method"}), beginSel),
                h("label", {class: "dlg-field"}, h("span", {class: "dlg-label", text: "Request body"}), beginBody)),
            section(2, "Passkey options", "Which begin response fields the passkey needs. Guessed from field names; check them.",
                optionsTable, preview),
            section(3, "Finish", "Called with what the passkey returned.",
                h("label", {class: "dlg-field"}, h("span", {class: "dlg-label", text: "Method"}), finishSel),
                h("label", {class: "dlg-field"}, h("span", {class: "dlg-label", text: "Request body"}), finishBody,
                    h("span", {class: "dlg-hint", text: "Fields mapped below replace these values."})),
                resultTable),
        ];

        const ready = (async () => {
            updateAuth();
            await loadFinish(false);
            await loadBegin(!item.id);
        })();

        let saved = null;
        const ok = await openFormDialog({
            title: item.id ? "Edit passkey flow" : "New passkey flow",
            description: "Maps a begin RPC's response to a passkey, and the passkey's result to a finish RPC's request.",
            body: form,
            className: "dialog-wide",
            submitLabel: item.id ? "Save" : "Save and run",
            onSubmit: async () => {
                await ready;
                const name = nameF.input.value.trim();
                if (!name) {
                    throw new Error("Give the flow a name.");
                }
                if (!f.begin.method || !f.finish.method) {
                    throw new Error("Choose the begin and finish methods.");
                }
                f.begin.request = Object.assign({}, f.begin.request, {data: parseArea(beginBody, "Begin request body")});
                f.finish.request = Object.assign({}, f.finish.request, {data: parseArea(finishBody, "Finish request body")});
                if (f.authenticator === "device") {
                    delete f.origin;
                } else if (!originHost(f.origin)) {
                    throw new Error("The origin must look like https://example.com.");
                }
                // drop mappings for fields of the other kind
                const keys = new Set(OPTION_FIELDS[kind].map(d => d.key).concat(["$whole"]));
                Object.keys(f.map).forEach(k => (!keys.has(k) || !f.map[k]) && delete f.map[k]);
                const parts = new Set(CREDENTIAL_PARTS[kind].map(p => p.key));
                Object.keys(f.result).forEach(k => {
                    const s = f.result[k];
                    if (!s || (s.from === "credential" && !parts.has(s.key))) {
                        delete f.result[k];
                    }
                });
                saved = await flowStore.save({id: item.id, name: name, kind: kind, flow: f});
            },
        });
        if (ok && saved) {
            await reloadPasskeys().catch(() => {});
            if (!item.id) {
                runFlow(saved);
            } else {
                toast("Saved “" + saved.name + "”", {variant: "success"});
            }
        }
    }

    // Starts a new flow from a response shown in the response panel.
    function newFlowFromResponse(src) {
        const kind = guessKind(src.method, src.message);
        openFlowEditor({
            name: flowKindLabel(kind) + " · " + src.method.replace(/^(Begin|Start)/, ""),
            kind: kind,
            flow: {
                authenticator: "virtual",
                origin: "https://localhost",
                begin: {service: src.service, method: src.method, request: src.request},
                finish: {service: "", method: "", request: {data: {}}},
                map: {},
                result: {},
            },
        }, src.message);
    }

    // Adds the "make a passkey flow" notice to a response that looks like
    // WebAuthn options.
    function offerPasskeyFlow(service, method, request, resp) {
        if (!passkeysAvailable() || !resp || resp.error) {
            return;
        }
        const msgs = (resp.responses || []).filter(m => !m.isError);
        if (msgs.length !== 1 || !looksLikePasskeyOptions(msgs[0].message)) {
            return;
        }
        const panel = qs('[data-panel="body"]', els.response);
        if (!panel) {
            return;
        }
        const existing = flows.filter(x => x.flow && x.flow.begin && x.flow.begin.service === service && x.flow.begin.method === method);
        const make = h("button", {type: "button", class: "btn btn-outline btn-xs"}, icon("plus", 12), "Make a passkey flow");
        make.addEventListener("click", () => newFlowFromResponse({service: service, method: method, request: request, message: msgs[0].message}));
        const runs = existing.slice(0, 2).map(x => {
            const b = h("button", {type: "button", class: "btn btn-primary btn-xs"}, icon("play", 12), "Run “" + x.name + "”");
            b.addEventListener("click", () => runFlow(x));
            return b;
        });
        panel.prepend(h("div", {class: "resp-section"}, h("div", {class: "notice pk-offer"}, icon("key", 16),
            h("span", {text: "This response has a passkey challenge."}), h("div", {class: "gu-spacer"}), ...runs, make)));
    }

    // ----- the Passkeys sheet -----

    function renderPasskeySheet() {
        const v = passkeyView;
        if (!v) {
            return;
        }
        const fl = flows.map(x => {
            const run = h("button", {type: "button", class: "btn btn-outline btn-xs"}, icon("play", 12), "Run");
            const edit = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Edit " + x.name, "data-tooltip": "Edit"}, icon("pencil", 13));
            const del = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Delete " + x.name, "data-tooltip": "Delete"}, icon("trash", 14));
            run.addEventListener("click", () => runFlow(x));
            edit.addEventListener("click", () => openFlowEditor(x));
            del.addEventListener("click", async () => {
                const ok = await confirmDialog({
                    title: "Delete “" + x.name + "”?",
                    description: "This removes the flow. Passkeys it made are kept.",
                    confirmLabel: "Delete",
                    destructive: true,
                });
                if (ok) {
                    try {
                        await flowStore.remove(x.id);
                        await reloadPasskeys();
                    } catch (e) {
                        toast("Couldn't delete the flow", {variant: "error", description: e.message});
                    }
                }
            });
            const fb = x.flow || {};
            return h("div", {class: "saved-item pk-item"},
                h("div", {class: "saved-main"},
                    h("div", {class: "saved-name"}, x.name, " ", h("span", {class: "badge badge-secondary", text: flowKindLabel(x.kind)})),
                    h("div", {class: "saved-meta mono", text: (fb.begin ? fb.begin.method : "?") + " → " + (fb.finish ? fb.finish.method : "?") +
                        (fb.authenticator === "device" ? " · device passkey" : " · " + (fb.origin || ""))})),
                h("div", {class: "hist-actions"}, run, edit, del));
        });
        v.flows.replaceChildren(...(fl.length ? fl : [h("p", {class: "muted text-sm",
            text: "No flows yet. Call a method that starts a passkey registration or login, then choose “Make a passkey flow” on its response."})]));

        const groups = new Map();
        passkeys.forEach(p => {
            if (!groups.has(p.rpId)) {
                groups.set(p.rpId, []);
            }
            groups.get(p.rpId).push(p);
        });
        const pk = [];
        for (const [rpId, items] of groups) {
            pk.push(h("div", {class: "pk-site", text: rpId}));
            for (const p of items) {
                const copy = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Copy credential ID", "data-tooltip": "Copy credential ID"}, icon("copy", 13));
                const del = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Delete passkey", "data-tooltip": "Delete"}, icon("trash", 14));
                copy.addEventListener("click", async () => {
                    const ok = await copyText(p.credentialId);
                    toast(ok ? "Copied the credential ID" : "Couldn't copy the credential ID", {variant: ok ? "success" : "error"});
                });
                del.addEventListener("click", async () => {
                    const ok = await confirmDialog({
                        title: "Delete this passkey?",
                        description: p.kind === "virtual"
                            ? "grpcui forgets " + (p.userName || "this passkey") + "'s key for " + p.rpId + ", so it can't sign in with it again. The server still lists it. You can't undo this."
                            : "grpcui forgets this record. The passkey itself stays on your device.",
                        confirmLabel: "Delete",
                        destructive: true,
                    });
                    if (ok) {
                        try {
                            await storageAPI("/passkeys/" + encodeURIComponent(p.id), {method: "DELETE"});
                            await reloadPasskeys();
                        } catch (e) {
                            toast("Couldn't delete the passkey", {variant: "error", description: e.message});
                        }
                    }
                });
                const meta = ["ID " + shortID(p.credentialId)];
                if (p.kind === "virtual") {
                    meta.push("sign count " + p.signCount);
                }
                meta.push(p.lastUsedAt ? "used " + formatTime(p.lastUsedAt) : "made " + formatTime(p.createdAt));
                pk.push(h("div", {class: "saved-item pk-item"},
                    h("div", {class: "saved-main"},
                        h("div", {class: "saved-name"}, p.userName || "(no name)", " ",
                            h("span", {class: "badge badge-outline", text: p.kind === "virtual" ? "grpcui" : "device"}), " ",
                            p.status === "pending" ? h("span", {class: "badge badge-warning", "data-tooltip": "The server hasn't accepted it", text: "pending"}) : null),
                        h("div", {class: "saved-meta mono", text: meta.join(" · ")})),
                    h("div", {class: "hist-actions"}, copy, del)));
            }
        }
        v.passkeys.replaceChildren(...(pk.length ? pk : [h("p", {class: "muted text-sm", text: "No passkeys yet. A registration flow makes one."})]));
    }

    function openPasskeySheet() {
        if (!passkeysAvailable()) {
            toast("Passkey flows need grpcui's database", {variant: "error", description: "Start grpcui with -db, or on a loopback address."});
            return;
        }
        const flowsEl = h("div", {class: "saved-list"});
        const pkEl = h("div", {class: "saved-list"});
        const newBtn = h("button", {type: "button", class: "btn btn-primary btn-sm"}, icon("plus", 14), "New flow");
        const fileInput = h("input", {type: "file", accept: "application/json,.json", class: "sr-only", tabindex: "-1", "aria-hidden": "true"});
        const importBtn = h("button", {type: "button", class: "btn btn-outline btn-sm"}, icon("upload", 14), "Import");
        const exportBtn = h("button", {type: "button", class: "btn btn-outline btn-sm"}, icon("download", 14), "Export…");
        importBtn.addEventListener("click", () => fileInput.click());
        fileInput.addEventListener("change", () => {
            const file = fileInput.files && fileInput.files[0];
            fileInput.value = "";
            if (file) {
                importSavedFile(file);
            }
        });
        exportBtn.addEventListener("click", () => openExportDialog({passkeyFlows: true}));
        openSheet({
            title: "Passkeys",
            description: "Flows run a server's passkey RPCs. grpcui's passkeys are kept in its database on this computer.",
            body: [h("h3", {class: "pk-heading", text: "Flows"}), flowsEl, h("h3", {class: "pk-heading", text: "Passkeys"}), pkEl, fileInput],
            footer: [importBtn, exportBtn, h("div", {class: "gu-spacer"}), newBtn],
            onClose: () => {
                passkeyView = null;
            },
        });
        passkeyView = {flows: flowsEl, passkeys: pkEl};
        newBtn.addEventListener("click", () => {
            const begin = state.service && state.method ? {service: state.service, method: state.method, request: currentRequestSnapshot().request} : null;
            openFlowEditor({
                name: "",
                kind: begin ? guessKind(begin.method) : "login",
                flow: {authenticator: "virtual", origin: "https://localhost", begin: begin, map: {}, result: {}},
            });
        });
        renderPasskeySheet();
        reloadPasskeys().catch(e => toast("Couldn't load passkeys", {variant: "error", description: e.message}));
    }

    if (passkeysBtn) {
        passkeysBtn.hidden = !storageURI;
        passkeysBtn.addEventListener("click", openPasskeySheet);
    }
    if (storageURI) {
        reloadPasskeys().catch(() => {});
    }

    // ---------------------------------------------------------------------
    // RPC flows
    //
    // A flow runs steps one after another. A step calls an RPC (or runs a
    // passkey flow) and can save values from the response, its headers or
    // its trailers into variables. Later steps, and any request when the
    // value is saved into an environment, use them as {{name}}: for example
    // log in, save the access token, and have global metadata send
    // "authorization: Bearer {{accessToken}}".
    // ---------------------------------------------------------------------

    const rpcFlowStore = makeCollection({
        path: "/rpcflows",
        localKey: `grpcui-rpcflows-${host}`,
        what: "flows",
        contentKey: f => canonicalJSON(f.flow || {}),
    });
    let rpcFlows = [];
    let rpcFlowsView = null;
    let flowSeq = 0;
    const flowsBtn = qs("#gu-flows-btn");

    async function reloadRpcFlows() {
        try {
            rpcFlows = await rpcFlowStore.list();
        } catch (e) {
            toast("Couldn't load flows", {variant: "error", description: e.message});
        }
        rpcFlows.sort((a, b) => a.name.localeCompare(b.name) || a.id - b.id);
        if (rpcFlowsView) {
            renderRpcFlowsSheet();
        }
    }

    function passkeyFlowFor(st) {
        return flows.find(x => x.id === st.passkeyFlowId) || (st.passkeyFlow ? flows.find(x => x.name === st.passkeyFlow) : null) || null;
    }

    function stepLabel(st) {
        if (st.name) {
            return st.name;
        }
        if (st.type === "passkey") {
            const pf = passkeyFlowFor(st);
            return "Passkey · " + (pf ? pf.name : st.passkeyFlow || "missing flow");
        }
        if (st.type === "input") {
            return "Ask · " + (st.label || (st.var ? "{{" + st.var + "}}" : "a value"));
        }
        if (st.type === "file") {
            return "Choose a file" + (st.label ? " · " + st.label : "");
        }
        if (st.type === "upload") {
            return "Upload the file";
        }
        return (st.service || "?") + "/" + (st.method || "?");
    }

    // The value an extraction takes from a step's result, or undefined.
    function extractValue(ex, result) {
        const from = ex.from || "response";
        if (from === "header" || from === "trailer") {
            const list = (result.raw && result.raw[from === "header" ? "headers" : "trailers"]) || [];
            const want = (ex.path || "").trim().toLowerCase();
            const m = list.find(x => (x.name || "").toLowerCase() === want);
            return m ? m.value : undefined;
        }
        const path = (ex.path || "").trim();
        return path ? getPath(result.message, path) : result.message;
    }

    function maskValue(v) {
        return v.length > 12 ? v.slice(0, 6) + "…" + v.slice(-4) : v;
    }

    // ----- running a flow -----

    // At most this many steps run in one flow run, so branches that loop
    // (such as asking for a code again) can't run forever.
    const MAX_FLOW_STEP_RUNS = 100;

    function newStepId() {
        return "s" + Math.random().toString(36).slice(2, 8);
    }

    // Gives every step an id, so branches can name it.
    function ensureStepIds(steps) {
        const seen = new Set();
        for (const st of steps) {
            if (!st.id || seen.has(st.id)) {
                let id;
                do {
                    id = newStepId();
                } while (seen.has(id));
                st.id = id;
            }
            seen.add(st.id);
        }
        return steps;
    }

    // The first branch of a step that matches its result, or null.
    function matchBranch(st, result) {
        for (const b of st.branches || []) {
            const w = b.when || {};
            if (w.error) {
                if (result.error) {
                    return b;
                }
            } else if (w.code) {
                if (result.error && result.code && result.code === String(w.code).trim().toUpperCase()) {
                    return b;
                }
            } else if (w.field) {
                const v = result.message ? getPath(result.message, w.field.trim()) : undefined;
                if (v !== undefined && v !== null) {
                    return b;
                }
            }
        }
        return null;
    }

    function branchWhenText(w) {
        w = w || {};
        return w.error ? "it failed" : w.code ? "status " + String(w.code).toUpperCase() : "“" + (w.field || "") + "” came back";
    }

    // The service and method whose response a step's result holds.
    function resultMethod(st) {
        if (st.type === "passkey") {
            const pf = passkeyFlowFor(st);
            return pf && pf.flow && pf.flow.finish ? pf.flow.finish : null;
        }
        return st.type === "rpc" ? st : null;
    }

    // The list an input step offers, from its choices.from (a {{variable}}
    // holding a JSON array, optionally with choices.path into it).
    function inputChoices(st, runVars) {
        const c = st.choices;
        const missing = new Set();
        let list = substitute(c.from.includes("{{") ? c.from : "{{" + c.from.trim() + "}}", resolveVars(runVars), missing);
        if (missing.size) {
            throw new Error("The list comes from " + Array.from(missing).map(n => "{{" + n + "}}").join(", ") + ", which isn't defined. Save it in an earlier step.");
        }
        if (typeof list === "string") {
            try {
                list = JSON.parse(list);
            } catch (e) {
                throw new Error("The list to choose from isn't JSON: " + list.slice(0, 80));
            }
        }
        if (c.path) {
            list = getPath(list, c.path);
        }
        if (!Array.isArray(list)) {
            throw new Error("The value to choose from isn't a list.");
        }
        return list;
    }

    // Asks for an input step's value in its row. Resolves to {value, item}
    // or null when the user stops the flow.
    function askInput(st, row, runVars) {
        return new Promise((resolve, reject) => {
            // the label may use variables, such as "The code sent to {{email}}"
            const label = st.label ? String(substitute(st.label, resolveVars(runVars))) : "Value for {{" + st.var + "}}";
            const form = h("form", {class: "flow-input"});
            const stop = h("button", {type: "button", class: "btn btn-ghost btn-sm"}, "Stop the flow");
            const go = h("button", {type: "submit", class: "btn btn-primary btn-sm"}, "Continue");
            let get;
            if (st.choices && st.choices.from) {
                let list;
                try {
                    list = inputChoices(st, runVars);
                } catch (e) {
                    reject(e);
                    return;
                }
                if (!list.length) {
                    reject(new Error("There is nothing to choose from: the list is empty."));
                    return;
                }
                const name = "gu-flow-choice-" + (++flowSeq);
                const labelOf = it => {
                    const l = st.choices.labelPath ? getPath(it, st.choices.labelPath) : undefined;
                    return l !== undefined && l !== null ? String(l) : typeof it === "object" ? JSON.stringify(it) : String(it);
                };
                const radios = list.map((it, i) => {
                    const r = h("input", {type: "radio", name: name, value: String(i), checked: i === 0});
                    const extra = st.choices.valuePath && it && typeof it === "object" ? getPath(it, st.choices.valuePath) : undefined;
                    return h("label", {class: "dlg-choice flow-input-choice"}, r,
                        h("span", null, h("span", {text: labelOf(it)}), extra !== undefined ? h("span", {class: "dlg-hint mono", text: String(extra)}) : null));
                });
                form.append(h("div", {class: "dlg-label", text: label}), h("div", {class: "flow-input-list"}, radios));
                get = () => {
                    const r = qs("input[type=radio]:checked", form);
                    const it = list[Number(r ? r.value : 0)];
                    const v = st.choices.valuePath ? getPath(it, st.choices.valuePath) : it;
                    return {value: v === undefined || v === null ? "" : typeof v === "string" ? v : JSON.stringify(v), item: it};
                };
            } else {
                const input = h("input", {class: "input input-sm" + (st.secret ? "" : " mono"), type: st.secret ? "password" : "text",
                    autocomplete: "off", spellcheck: "false", placeholder: st.placeholder || "", "aria-label": label});
                form.append(h("label", {class: "dlg-field"}, h("span", {class: "dlg-label", text: label}), input));
                get = () => ({value: input.value, item: input.value});
                setTimeout(() => input.focus(), 0);
            }
            form.append(h("div", {class: "flow-input-actions"}, stop, go));
            row.set("waiting", st.choices && st.choices.from ? "Waiting for your choice…" : "Waiting for you…");
            qs(".pk-step-json", row.el).appendChild(form);
            form.addEventListener("submit", e => {
                e.preventDefault();
                const got = get();
                form.remove();
                resolve(got);
            });
            stop.addEventListener("click", () => {
                form.remove();
                resolve(null);
            });
        });
    }

    // ----- files and uploads (see internal/flows/upload.go) -----

    function fileSize(n) {
        const units = ["bytes", "KB", "MB", "GB", "TB"];
        let i = 0;
        let x = n;
        while (x >= 1000 && i < units.length - 1) {
            x /= 1000;
            i++;
        }
        return i ? x.toFixed(x < 10 ? 1 : 0) + " " + units[i] : plural(n, "byte");
    }

    // Shows a form in a step's row. Resolves to what get returns, or null when
    // the user stops the flow.
    function askInRow(row, text, body, goLabel, get) {
        return new Promise(resolve => {
            const stop = h("button", {type: "button", class: "btn btn-ghost btn-sm"}, "Stop the flow");
            const go = h("button", {type: "submit", class: "btn btn-primary btn-sm"}, goLabel);
            const form = h("form", {class: "flow-input"}, body, h("div", {class: "flow-input-actions"}, stop, go));
            row.set("waiting", text);
            qs(".pk-step-json", row.el).appendChild(form);
            form.addEventListener("submit", e => {
                e.preventDefault();
                const got = get();
                if (got) {
                    form.remove();
                    resolve(got);
                }
            });
            stop.addEventListener("click", () => {
                form.remove();
                resolve(null);
            });
        });
    }

    const SUM_FIELDS = ["sha256", "sha256_base64", "md5", "md5_base64"];

    // Whether a file step needs the checksums, for which all of it is read.
    function needsSums(st) {
        const is = p => SUM_FIELDS.includes((p || "").trim());
        return (st.extract || []).some(ex => !(ex.path || "").trim() || is(ex.path)) ||
            (st.branches || []).some(b => is(b.when && b.when.field) || is(b.then && b.then.detailPath));
    }

    async function runFileStep(st, row, runVars, run) {
        const label = st.label ? String(substitute(st.label, resolveVars(runVars))) : "Which file?";
        const input = h("input", {type: "file", class: "input input-sm", "aria-label": label});
        const file = await askInRow(row, "Waiting for a file…", [h("div", {class: "dlg-label", text: label}), input], "Continue", () => {
            const f = input.files && input.files[0];
            if (!f) {
                input.click();
            }
            return f;
        });
        if (!file) {
            return {stopped: true};
        }
        const message = {name: file.name, size: file.size, type: file.type || "application/octet-stream"};
        if (needsSums(st)) {
            row.set("running", "Reading the file…");
            Object.assign(message, await fileSums(file));
        }
        run.files.set(st.id, file);
        return {message: message};
    }

    // The checksums come from grpcui: browsers have no MD5, and would need the
    // whole file in memory.
    async function fileSums(file) {
        if (!uploadURI) {
            throw new Error("This grpcui doesn't allow uploads, which checksums of files need. See its -upload-host argument.");
        }
        let resp;
        try {
            resp = await fetch(uploadURI + "/sums", {method: "POST", headers: requestHeaders(uploadURI + "/sums", "POST", false), body: file, credentials: "same-origin"});
        } catch (e) {
            throw new Error("Couldn't read the file. It may have changed since you chose it.");
        }
        if (!resp.ok) {
            throw new Error((await resp.text()).trim() || "HTTP " + resp.status);
        }
        return resp.json();
    }

    // The servers that files may be sent to without asking again, in this
    // browser.
    const UPLOAD_HOSTS_KEY = "grpcui-upload-hosts";
    function uploadHosts() {
        const list = storage.getJSON(UPLOAD_HOSTS_KEY, []);
        return Array.isArray(list) ? list : [];
    }

    async function runUploadStep(st, row, runVars, run) {
        const at = run.steps.findIndex(x => x.id === st.file && x.type === "file");
        if (at < 0) {
            return {error: "The step that chooses the file for this upload no longer exists."};
        }
        const file = run.files.get(st.file);
        if (!file) {
            return {error: "Step " + (at + 1) + " hasn't chosen a file yet."};
        }
        const vars = resolveVars(runVars);
        // unlike a call, this sends nothing if a variable isn't defined: the
        // address would lead elsewhere
        const missing = new Set();
        const fill = v => substituteText(v || "", vars, missing);
        const from = (st.headersFrom || "").trim();
        const spec = {
            method: st.method || "PUT",
            url: fill(st.url),
            headersFrom: fill(from && !from.includes("{{") ? "{{" + from + "}}" : from),
            headers: (st.headers || []).filter(m => m.enabled !== false && (m.name || "").trim()).map(m => ({name: fill(m.name), value: fill(m.value)})),
            size: file.size,
        };
        if (missing.size) {
            return {error: "Nothing was uploaded, because " + Array.from(missing).map(n => "{{" + n + "}}").join(", ") + " isn't defined.", missing: missing};
        }
        if (!uploadURI) {
            return {error: "This grpcui doesn't allow uploads. See its -upload-host argument."};
        }
        const to = await api(uploadURI + "/check", {method: "POST", body: spec});
        if (run.closed) {
            return {stopped: true}; // there is no way to stop it any more
        }
        if (to.error) {
            return {error: to.error};
        }
        if (!to.listed && !uploadHosts().includes(to.origin)) {
            const keep = h("input", {type: "checkbox", class: "checkbox"});
            const ok = await askInRow(row, "Waiting for you…", [
                h("div", {class: "dlg-label"}, "Send " + file.name + " (" + fileSize(file.size) + ") to ", h("strong", {class: "mono", text: to.origin}), "?"),
                h("div", {class: "muted text-sm mono flow-upload-target", text: spec.method + " " + to.target}),
                to.headers.length ? h("div", {class: "muted text-sm", text: "With the headers " + to.headers.join(", ")}) : null,
                h("label", {class: "dlg-choice"}, keep, h("span", {text: "Don't ask again for this server"})),
            ], "Upload", () => true);
            if (!ok) {
                return {stopped: true};
            }
            if (keep.checked) {
                storage.set(UPLOAD_HOSTS_KEY, JSON.stringify(uploadHosts().concat([to.origin])));
            }
        }
        const res = await sendFile(spec, file, row);
        if (!res) {
            return {stopped: true};
        }
        res.origin = to.origin;
        return res;
    }

    // Sends the file through grpcui, since storage servers rarely allow other
    // sites' pages. Resolves to the step's result, or null if it was stopped.
    function sendFile(spec, file, row) {
        return new Promise(resolve => {
            const xhr = new XMLHttpRequest();
            const bar = h("progress", {class: "flow-upload-bar", max: "100", value: "0", "aria-label": "Uploaded"});
            const stop = h("button", {type: "button", class: "btn btn-ghost btn-sm"}, "Stop the upload");
            const box = h("div", {class: "flow-input"}, bar, h("div", {class: "flow-input-actions"}, stop));
            row.set("running", "Uploading " + file.name + "…");
            qs(".pk-step-json", row.el).appendChild(box);
            const end = res => {
                box.remove();
                resolve(res);
            };
            stop.addEventListener("click", () => {
                xhr.abort();
                end(null);
            });
            const text = qs(".pk-step-detail", row.el);
            xhr.upload.addEventListener("progress", e => {
                const part = e.total ? Math.min(100, Math.floor(100 * e.loaded / e.total)) : 0;
                bar.value = part;
                text.textContent = part < 100 ? "Uploading " + file.name + ": " + part + "% of " + fileSize(file.size) : "Waiting for the server to answer…";
            });
            xhr.addEventListener("load", () => {
                if (xhr.status !== 200) {
                    end({error: (xhr.responseText || "").trim() || "HTTP " + xhr.status});
                    return;
                }
                const r = JSON.parse(xhr.responseText);
                end({error: r.error, code: r.code, message: r.message, raw: {headers: r.headers, trailers: []}});
            });
            // also if the file was changed or removed meanwhile
            xhr.addEventListener("error", () => end({error: "Couldn't send the file to grpcui. Check that it's still running and that the file hasn't changed."}));
            xhr.open("POST", uploadURI);
            const headers = requestHeaders(uploadURI, "POST", false);
            Object.keys(headers).forEach(k => xhr.setRequestHeader(k, headers[k]));
            const form = new FormData();
            form.append("spec", JSON.stringify(spec));
            form.append("file", file);
            xhr.send(form);
        });
    }

    // ----- running a step -----

    // Runs one step. Returns {message, raw, error, code, sent, missing,
    // schema, stopped}. run has the steps and the files chosen so far.
    async function runFlowStep(st, row, runVars, run) {
        if (st.type === "input") {
            const got = await askInput(st, row, runVars);
            if (!got) {
                return {stopped: true};
            }
            return {message: got.item && typeof got.item === "object" ? got.item : {value: got.value}, inputValue: got.value};
        }
        if (st.type === "file") {
            return runFileStep(st, row, runVars, run);
        }
        if (st.type === "upload") {
            return runUploadStep(st, row, runVars, run);
        }
        if (st.type === "passkey") {
            const pf = passkeyFlowFor(st);
            if (!passkeysAvailable()) {
                return {error: "Passkey flows need grpcui's database."};
            }
            if (!pf) {
                return {error: "The passkey flow this step runs no longer exists. Edit the flow to choose another."};
            }
            row.set("running", "Running " + pf.name + "…");
            const sub = passkeySteps(pf);
            qs(".pk-step-main", row.el).appendChild(h("ol", {class: "pk-steps pk-substeps"}, Object.values(sub).map(s => s.el)));
            const res = await executePasskeyFlow(pf, sub, runVars, run.uploads);
            return res.ok ? {message: res.message, raw: res.raw}
                : {error: res.error, code: res.code, message: res.message, raw: res.raw, method: res.method};
        }
        if (!hasMethod(st.service, st.method)) {
            return {error: st.service + "/" + st.method + " isn't on this server."};
        }
        row.set("running", "Calling the server…");
        const req = st.request || {};
        return callFlowRPC({service: st.service, method: st.method, request: req}, isUnset(req.data) ? {} : req.data, runVars, run.uploads);
    }

    async function runRpcFlow(item) {
        const steps = ensureStepIds(((item.flow && item.flow.steps) || []).map(st => Object.assign({}, st)));
        if (!steps.length) {
            toast("“" + item.name + "” has no steps yet", {description: "Edit it to add some."});
            return;
        }
        const list = h("ol", {class: "pk-steps"});
        // the row of each step's first run; later runs (after a branch
        // goes back) add rows at the end
        const firstRows = steps.map((st, i) => {
            const r = stepRow((i + 1) + ". " + stepLabel(st));
            r.set("pending", "");
            list.appendChild(r.el);
            return r;
        });
        const used = new Set();
        const rowFor = i => {
            if (!used.has(i)) {
                used.add(i);
                return firstRows[i];
            }
            const r = stepRow((i + 1) + ". " + stepLabel(steps[i]) + " (again)");
            list.appendChild(r.el);
            return r;
        };
        const varsEl = h("div", {class: "flow-vars"});
        const genEl = h("div", {class: "flow-vars flow-gen"});
        const genVars = [];
        const summary = h("div", {class: "pk-run-summary"});
        const closeBtn = h("button", {type: "button", class: "btn btn-outline btn-sm"}, "Close");
        const editBtn = h("button", {type: "button", class: "btn btn-ghost btn-sm"}, icon("pencil", 14), "Edit flow");
        const againBtn = h("button", {type: "button", class: "btn btn-primary btn-sm", disabled: true}, icon("play", 14), "Run again");
        const env = activeEnv();
        const dlg = h("dialog", {class: "dialog dialog-wide", "aria-label": "Run " + item.name},
            h("h2", {class: "dialog-title"}, item.name, " ", h("span", {class: "badge badge-secondary", text: plural(steps.length, "step")})),
            h("p", {class: "dialog-desc", text: env ? "Environment: " + env.name : "No environment selected: variables come from Globals."}),
            genEl,
            list,
            varsEl,
            summary,
            h("div", {class: "dialog-actions"}, editBtn, h("div", {class: "gu-spacer"}), closeBtn, againBtn));
        closeBtn.addEventListener("click", () => dlg.close());
        againBtn.addEventListener("click", () => {
            dlg.close();
            runRpcFlow(rpcFlows.find(x => x.id === item.id) || item);
        });
        editBtn.addEventListener("click", () => {
            dlg.close();
            openRpcFlowEditor(rpcFlows.find(x => x.id === item.id) || item);
        });
        // closing the dialog while a step waits for input stops the flow
        let closed = false;
        const uploads = steps.some(st => st.type === "upload");
        const run = {steps: steps, files: new Map(), uploads: uploads, closed: false};
        dlg.addEventListener("close", () => {
            closed = run.closed = true;
            qsa(".flow-input .btn-ghost", dlg).forEach(b => b.click());
            dlg.remove();
        });
        ROOT.appendChild(dlg);
        dlg.showModal();

        if (steps.some(st => st.type === "passkey") && passkeysAvailable()) {
            await reloadPasskeys().catch(() => {});
        }
        // this run's own variables, used only by its steps
        const runVars = new Map();
        const setVars = [];
        // addresses that files are uploaded to are credentials, whatever is in
        // their query
        const hide = v => uploads ? hideQueries(v, true) : v;
        const namesIn = get => new Set(steps.filter(st => st.type === "upload").flatMap(st => Array.from(get(st.url || "").matchAll(VAR_RE), m => m[1])));
        const addresses = namesIn(url => url), queries = namesIn(url => queryStart(url) < 0 ? "" : url.slice(queryStart(url)));
        const isCredential = (name, value) => queries.has(name) || addresses.has(name) && /[?&=]|:\/\/[^/]*@/.test(value);
        // how the run ended: {kind: "success" | "outcome" | "fail" |
        // "stopped", text, detail}
        let end = null;
        let continued = 0;
        const saveVar = async (name, value, saveTo) => {
            runVars.set(name, value);
            let where = "this run only";
            if (saveTo === "env" || saveTo === "global") {
                where = await setVariable(saveTo, name, value, isCredential(name, value));
            }
            setVars.push({name: name, value: value, where: where});
            return where;
        };
        try {
            // values made up for this run, the same in every step
            const gens = (item.flow && item.flow.generate) || [];
            for (const g of gens) {
                const missing = new Set();
                const value = String(substitute(g.value || "", resolveVars(runVars), missing));
                if (missing.size) {
                    throw new Error("Generated value {{" + g.var + "}} uses " + Array.from(missing).map(n => "{{" + n + "}}").join(", ") + ", which " + (missing.size === 1 ? "isn't" : "aren't") + " defined.");
                }
                runVars.set(g.var, value);
                let where = "this run only";
                if (g.saveTo === "env" || g.saveTo === "global") {
                    where = await setVariable(g.saveTo, g.var, value, isCredential(g.var, value));
                }
                genVars.push({name: g.var, value: hide(value), where: where});
            }
            if (genVars.length) {
                genEl.replaceChildren(h("h3", {class: "md-title", text: "Generated for this run"}),
                    h("div", {class: "flow-vars-list"}, genVars.map(v => h("div", {class: "flow-var"},
                        h("span", {class: "mono", text: "{{" + v.name + "}}"}),
                        h("span", {class: "mono", text: v.value, title: v.value}),
                        h("span", {class: "badge badge-outline", text: v.where})))));
            }
            let pc = 0;
            let runs = 0;
            while (pc < steps.length && !end) {
                if (closed) {
                    end = {kind: "stopped", text: "The run was closed."};
                    break;
                }
                if (++runs > MAX_FLOW_STEP_RUNS) {
                    end = {kind: "fail", text: "The flow ran " + MAX_FLOW_STEP_RUNS + " steps without finishing. Check its branches for a loop."};
                    break;
                }
                const st = steps[pc];
                const n = pc + 1;
                const row = rowFor(pc);
                let result;
                try {
                    result = await runFlowStep(st, row, runVars, run);
                } catch (e) {
                    result = {error: e.message || String(e)};
                }
                if (closed && !result.stopped) {
                    // closed while the step ran: save nothing more
                    end = {kind: "stopped", text: "The run was closed."};
                    break;
                }
                if (result.stopped) {
                    row.set("skipped", "Stopped by you");
                    end = {kind: "stopped", text: "Stopped by you at step " + n + "."};
                    break;
                }
                if (st.type === "input" && !result.error) {
                    try {
                        await saveVar(st.var, result.inputValue, st.saveTo || "flow");
                    } catch (e) {
                        result = Object.assign({}, result, {error: "Couldn't save {{" + st.var + "}}: " + (e.message || e)});
                    }
                }

                const branch = matchBranch(st, result);
                // the schema of the response, for its oneofs
                let schema = null;
                const m = result.method || resultMethod(st);
                if (result.message && m && hasMethod(m.service, m.method)) {
                    try {
                        schema = await methodSchema(m.service, m.method);
                    } catch (e) {
                        // no schema: no oneof notes
                    }
                }
                const problems = [];
                const got = {};
                if (!result.error) {
                    for (const ex of st.extract || []) {
                        const val = extractValue(ex, result);
                        if (val === undefined || val === null) {
                            // not an error when a branch matched, or the
                            // value is in a case of a oneof other than the
                            // one that came back
                            if (!branch && !(schema && inOtherOneofCase(schema, schema.responseType, result.message, ex))) {
                                const what = ex.from === "header" ? "header " + ex.path : ex.from === "trailer" ? "trailer " + ex.path : (ex.path || "the response");
                                problems.push("nothing at " + what + " for {{" + ex.var + "}}");
                            }
                            continue;
                        }
                        const str = typeof val === "string" ? val : JSON.stringify(val);
                        try {
                            await saveVar(ex.var, str, ex.saveTo);
                            if (ex.header) {
                                await useVarAsHeader(ex.header, ex.prefix || "", ex.var);
                            }
                            got[ex.var] = str;
                        } catch (e) {
                            problems.push("couldn't save {{" + ex.var + "}}: " + (e.message || e));
                        }
                    }
                }
                const error = hide(result.error || (problems.length ? "Couldn't save variables: " + problems.join("; ") : ""));

                // what the step's row says
                const notes = [];
                if (schema) {
                    const cases = oneofCases(schema, schema.responseType, result.message);
                    if (cases.length) {
                        notes.push("Result: " + cases.map(c => c.field).join(", "));
                    }
                }
                if (result.code) {
                    notes.push(result.code);
                }
                if (result.missing && result.missing.size) {
                    notes.push("Not defined: " + Array.from(result.missing).map(x => "{{" + x + "}}").join(", "));
                }
                if (Object.keys(got).length) {
                    notes.push("Saved " + Object.keys(got).map(x => "{{" + x + "}}").join(", "));
                }
                if (st.type === "input" && !result.error) {
                    notes.push("{{" + st.var + "}} = " + (st.secret ? "••••" : maskValue(String(result.inputValue))));
                }
                let next = pc + 1;
                if (branch) {
                    const t = branch.then || {};
                    const why = "Because " + branchWhenText(branch.when);
                    if (t.goto) {
                        const j = steps.findIndex(x => x.id === t.goto);
                        if (j < 0) {
                            end = {kind: "fail", text: "Step " + n + " goes to a step that no longer exists."};
                        } else {
                            next = j;
                            notes.push(why + ", going to step " + (j + 1));
                        }
                    } else if (t.end === "outcome") {
                        const detail = t.detailPath && result.message ? getPath(result.message, t.detailPath) : undefined;
                        end = {kind: "outcome", text: t.label || ("Ended at step " + n), detail: detail === undefined ? "" : typeof detail === "string" ? hide(detail) : JSON.stringify(hide(detail))};
                        notes.push(why + ", the flow ends here");
                    } else if (t.end === "success") {
                        end = {kind: "success"};
                        notes.push(why + ", the flow is done");
                    } else if (t.end === "fail") {
                        end = {kind: "fail", text: "Step " + n + ": " + (error || t.label || branchWhenText(branch.when))};
                        notes.push(why + ", the flow fails");
                    }
                }
                const failedHere = error && (!branch || (branch.then && branch.then.end === "fail"));
                const shown = hide(result.message !== undefined ? result.message : result.raw || undefined);
                if (failedHere) {
                    row.set("failed", [error].concat(notes).join(" · ") + (st.onError === "continue" && !branch ? " (kept going)" : ""), shown, result.message ? "Response" : "What happened");
                } else if (branch) {
                    row.set(error ? "branched" : "done", notes.join(" · "), shown, result.message ? "Response" : "What happened");
                } else {
                    row.set("done", notes.join(" · ") || "Done", st.type === "input" ? undefined : shown, "Response");
                }
                const violations = result.message !== undefined ? findViolations(hide(result.message))
                    : findViolations(hide(result.raw && result.raw.error && (result.raw.error.details || []).map(d => d.message)), true);
                if (violations.length) {
                    qs(".pk-step-detail", row.el).after(violationList(violations));
                }
                if (result.sent !== undefined) {
                    row.add("Request sent", hide(result.sent));
                }
                if (result.origin && uploadHosts().includes(result.origin)) {
                    const forget = h("button", {type: "button", class: "btn btn-ghost btn-xs"}, "Ask again before sending to " + result.origin);
                    forget.addEventListener("click", () => {
                        storage.set(UPLOAD_HOSTS_KEY, JSON.stringify(uploadHosts().filter(x => x !== result.origin)));
                        forget.remove();
                    });
                    qs(".pk-step-json", row.el).appendChild(forget);
                }
                if (end) {
                    break;
                }
                if (failedHere) {
                    if (st.onError === "continue" && !branch) {
                        continued++;
                    } else {
                        end = {kind: "fail", text: "Step " + n + ": " + error};
                        break;
                    }
                }
                pc = next;
            }
        } catch (e) {
            if (debug) {
                console.trace(e);
            }
            end = {kind: "fail", text: hide(e.message || String(e))};
        } finally {
            qsa(".pk-step", list).forEach(r => {
                if (r.dataset.state === "pending") {
                    r.dataset.state = "skipped";
                    qs(".pk-step-detail", r).textContent = "Not run";
                }
            });
            againBtn.disabled = false;
            updateCurlCommand();
        }
        if (setVars.length) {
            varsEl.replaceChildren(h("h3", {class: "md-title", text: "Variables saved"}),
                h("div", {class: "flow-vars-list"}, setVars.map(v => h("div", {class: "flow-var"},
                    h("span", {class: "mono", text: "{{" + v.name + "}}"}),
                    h("span", {class: "mono muted", text: maskValue(hide(v.value)), title: hide(v.value)}),
                    h("span", {class: "badge badge-outline", text: v.where})))));
        }
        end = end || {kind: "success"};
        if (end.kind === "fail") {
            summary.replaceChildren(alertBox("destructive", "The flow stopped", end.text));
        } else if (end.kind === "stopped") {
            summary.replaceChildren(alertBox("default", "Stopped", end.text));
        } else if (end.kind === "outcome") {
            summary.replaceChildren(h("div", {class: "alert alert-outcome", role: "status"}, icon("info", 16),
                h("div", {class: "alert-body"}, h("div", {class: "alert-title", text: "Outcome: " + end.text}),
                    end.detail ? h("div", {class: "alert-desc", text: end.detail}) : null)));
        } else {
            summary.replaceChildren(h("div", {class: "alert alert-success", role: "status"}, icon("check-circle", 16),
                h("div", {class: "alert-body"}, h("div", {class: "alert-title", text: continued ? "Finished, with " + plural(continued, "failed step") : "Finished"}))));
        }
        return end;
    }

    // ----- the flow editor -----

    function labelled(label, control, hint) {
        return h("label", {class: "dlg-field"}, h("span", {class: "dlg-label", text: label}), control,
            hint ? h("span", {class: "dlg-hint", text: hint}) : null);
    }

    function newRpcStep(fromCurrent) {
        if (fromCurrent && state.service && state.schemaReady) {
            const snap = currentRequestSnapshot().request;
            return {
                type: "rpc", service: state.service, method: state.method,
                request: {data: snap.data, metadata: (snap.metadata || []).map(m => ({name: m.name, value: m.value, enabled: true}))},
                extract: [],
            };
        }
        return {type: "rpc", service: "", method: "", request: {data: {}, metadata: []}, extract: []};
    }

    // A variable name for a response field path: its last part in
    // camelCase ("pass.desk_token" → "deskToken").
    function varNameFor(path) {
        const last = pathParts(path).filter(p => typeof p === "string").pop() || "value";
        return last.replace(/[_-]+([a-zA-Z0-9])/g, (m, c) => c.toUpperCase());
    }

    // Compares field and variable names, ignoring case and _ or -.
    function nameKey(name) {
        return String(name).replace(/[_-]/g, "").toLowerCase();
    }

    // Fills fields of a request (data, for the method with schema) that
    // are not set and whose names match one of vars (variable names) with
    // "{{var}}". Fields are written under their JSON names, inside parent
    // messages already in the request under either name; at most one case
    // of a oneof is filled, and none if another case is set. Message fields
    // that are optional or in a oneof are only filled in if already there.
    // Returns {data, count}.
    function inferRequest(schema, data, vars) {
        const byKey = new Map();
        vars.forEach(v => byKey.has(nameKey(v)) || byKey.set(nameKey(v), v));
        let count = 0;
        const out = JSON.parse(JSON.stringify(data && typeof data === "object" && !Array.isArray(data) ? data : {}));
        const has = (obj, k) => !!k && Object.prototype.hasOwnProperty.call(obj, k);
        const keyIn = (obj, f) => has(obj, f.name) ? f.name : has(obj, f.protoName) ? f.protoName : null;
        // fills the fields of obj, a message of type t; says if it set any
        const walk = (t, obj, depth, seen) => {
            const fill = (f, inOneof) => {
                if (f.isArray || f.isMap) {
                    return false;
                }
                const existing = keyIn(obj, f);
                if (f.isMessage && !LEAF_MESSAGES.has(f.type)) {
                    if (depth >= 4 || seen.has(f.type) || (!existing && inOneof)) {
                        return false;
                    }
                    const child = existing ? obj[existing] : {};
                    if (child === null || typeof child !== "object" || Array.isArray(child)) {
                        return false;
                    }
                    const did = walk(f.type, child, depth + 1, new Set(seen).add(f.type));
                    if (did && !existing) {
                        obj[f.name] = child;
                    }
                    return did;
                }
                if (existing) {
                    return false;
                }
                const v = byKey.get(nameKey(f.protoName || f.name));
                if (!v) {
                    return false;
                }
                obj[f.name] = "{{" + v + "}}";
                count++;
                return true;
            };
            let any = false;
            for (const f of (schema.messageTypes || {})[t] || []) {
                if (!isOneOf(f)) {
                    any = fill(f, false) || any;
                    continue;
                }
                const cases = f.oneOfFields || [];
                const chosen = cases.find(c => keyIn(obj, c));
                if (chosen) {
                    any = fill(chosen, true) || any;
                } else {
                    for (const c of cases) {
                        if (fill(c, true)) {
                            any = true;
                            break;
                        }
                    }
                }
            }
            return any;
        };
        walk(schema.requestType, out, 0, new Set([schema.requestType]));
        return {data: out, count: count};
    }

    function openRpcFlowEditor(item) {
        item = JSON.parse(JSON.stringify(item || {name: "", flow: {steps: []}}));
        item.flow = item.flow || {};
        const steps = item.flow.steps = ensureStepIds(Array.isArray(item.flow.steps) ? item.flow.steps : []);
        const nameF = dialogField("Name", {value: item.name || "", placeholder: "Log in and save the token"});
        const list = h("div", {class: "flow-steps"});

        // values made up at the start of each run
        const gens = item.flow.generate = Array.isArray(item.flow.generate) ? item.flow.generate.map(g => Object.assign({}, g)) : [];
        const genList = h("div", {class: "flow-extract"});
        function genRow(g) {
            const v = h("input", {class: "input input-sm mono", placeholder: "name", value: g.var || "", "aria-label": "Variable name", spellcheck: "false"});
            const val = h("input", {class: "input input-sm mono", placeholder: "{{$email}}", value: g.value || "", "aria-label": "How to make the value", spellcheck: "false"});
            const sample = h("div", {class: "muted mono text-sm gen-sample"});
            const updSample = () => {
                const missing = new Set();
                const out = String(substitute(val.value, resolveVars(), missing));
                sample.textContent = val.value ? "e.g. " + out + (missing.size ? "  (not defined: " + Array.from(missing).join(", ") + ")" : "") : "";
            };
            const save = h("select", {class: "select input-sm", "aria-label": "Save it to"},
                h("option", {value: "flow", text: "→ this run only"}),
                h("option", {value: "env", text: "→ selected environment"}),
                h("option", {value: "global", text: "→ globals"}));
            save.value = g.saveTo || "flow";
            const del = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Remove", "data-tooltip": "Remove"}, icon("x", 14));
            const row = h("div", {class: "flow-gen-row"}, v, val, builtinPicker(val), save, del);
            const el = h("div", {class: "flow-gen-item"}, row, sample);
            v.addEventListener("input", () => {
                g.var = v.value.trim();
            });
            val.addEventListener("input", () => {
                g.value = val.value;
                updSample();
            });
            save.addEventListener("change", () => {
                g.saveTo = save.value;
            });
            del.addEventListener("click", () => {
                gens.splice(gens.indexOf(g), 1);
                el.remove();
            });
            updSample();
            return el;
        }
        gens.forEach(g => genList.appendChild(genRow(g)));
        const addGen = h("button", {type: "button", class: "btn btn-ghost btn-xs md-add"}, icon("plus", 14), "Add a generated value");
        addGen.addEventListener("click", () => {
            const g = {var: "", value: "{{$uuid}}", saveTo: "flow"};
            gens.push(g);
            const el = genRow(g);
            genList.appendChild(el);
            qs("input", el).focus();
        });
        const genBox = h("div", {class: "card flow-gen-edit"},
            h("h3", {class: "md-title", text: "Generated for each run"}),
            h("p", {class: "muted text-sm", text: "Made up when the flow starts, then the same in every step: use them as {{name}}. " +
                "Each run makes new ones, so values the server only accepts once (an email to sign up, an order ID) don't clash when you run the flow again."}),
            genList, addGen);
        const areas = new Map(); // step -> request textarea

        // the variables a step can use: generated ones, and those saved by
        // the steps before it
        function varsBefore(st) {
            const out = gens.map(g => g.var).filter(Boolean);
            for (const x of steps) {
                if (x === st) {
                    break;
                }
                if (x.type === "input" && x.var) {
                    out.push(x.var);
                }
                (x.extract || []).forEach(ex => ex.var && out.push(ex.var));
            }
            return out;
        }

        // plain options for the paths of steps without a schema
        const FILE_FIELDS = {name: "the file name", size: "in bytes", type: "such as video/mp4", sha256: "checksum in hex", sha256_base64: "checksum in base64",
            md5: "checksum in hex", md5_base64: "checksum in base64, for Content-MD5"};
        const HTTP_STATUSES = ["400", "403", "404", "409", "411", "412", "413", "500", "503"];
        const statusList = h("datalist", {id: "gu-flow-statuses-" + (++flowSeq)}, HTTP_STATUSES.map(c => h("option", {value: c})));

        function fileStepFields(st, nameIn) {
            const label = h("input", {class: "input input-sm", value: st.label || "", placeholder: "The video to upload", "aria-label": "What to ask"});
            label.addEventListener("input", () => {
                st.label = label.value.trim() || undefined;
                nameIn.placeholder = stepLabel(Object.assign({}, st, {name: ""}));
            });
            return [labelled("Ask for", label, "The flow pauses here until you choose a file. Put this before the call that needs its name or size.")];
        }

        function uploadStepFields(st) {
            const files = steps.filter(x => x.type === "file");
            const file = h("select", {class: "select input-sm", "aria-label": "File"},
                h("option", {value: "", text: files.length ? "Choose a step…" : "Add a “Choose a file” step first"}),
                files.map(x => h("option", {value: x.id, text: (steps.indexOf(x) + 1) + ". " + stepLabel(x), selected: x.id === st.file})));
            const method = h("select", {class: "select input-sm", "aria-label": "HTTP method"}, ["PUT", "POST"].map(m => h("option", {value: m, text: m, selected: m === (st.method || "PUT")})));
            const url = h("input", {class: "input input-sm mono", value: st.url || "", placeholder: "{{uploadUrl}}", "aria-label": "Address", spellcheck: "false"});
            const from = h("input", {class: "input input-sm mono", value: st.headersFrom || "", placeholder: "{{uploadHeaders}} (optional)", "aria-label": "Variable with headers", spellcheck: "false"});
            file.addEventListener("change", () => {
                st.file = file.value;
            });
            method.addEventListener("change", () => {
                st.method = method.value;
            });
            url.addEventListener("input", () => {
                st.url = url.value.trim();
            });
            from.addEventListener("input", () => {
                st.headersFrom = from.value.trim() || undefined;
            });
            st.headers = (st.headers || []).map(m => ({name: m.name || "", value: m.value || "", enabled: m.enabled !== false}));
            const cont = h("input", {type: "checkbox", class: "checkbox", checked: st.onError === "continue"});
            cont.addEventListener("change", () => {
                st.onError = cont.checked ? "continue" : undefined;
            });
            return [
                labelled("File", file),
                labelled("Send to", h("div", {class: "flow-upload-to"}, method, url), "An address the server gave out, saved by an earlier step. What is after the ? stays hidden in results and history."),
                labelled("Headers from", from, "A variable that holds a map of headers from the server's answer, if there is one."),
                h("details", {class: "flow-md", open: st.headers.length > 0},
                    h("summary", {text: "Headers for the upload"}),
                    h("p", {class: "muted text-sm", text: "Such as Content-Type: {{fileType}}. Only these are sent, never the metadata of your calls."}),
                    metadataEditor(st.headers, () => {})),
                h("label", {class: "dlg-choice"}, cont, h("span", {text: "Keep going if this step fails"})),
            ];
        }

        const codesList = h("datalist", {id: "gu-flow-codes-" + (++flowSeq)}, GRPC_CODES.slice(1).map(c => h("option", {value: c})));

        function inputStepFields(st, nameIn) {
            const label = h("input", {class: "input input-sm", value: st.label || "", placeholder: "The code from the email", "aria-label": "What to ask"});
            const v = h("input", {class: "input input-sm mono", value: st.var || "", placeholder: "code", "aria-label": "Variable name", spellcheck: "false"});
            const save = h("select", {class: "select input-sm", "aria-label": "Save it to"},
                h("option", {value: "flow", text: "→ this run only"}),
                h("option", {value: "env", text: "→ selected environment"}),
                h("option", {value: "global", text: "→ globals"}));
            save.value = st.saveTo || "flow";
            const secret = h("input", {type: "checkbox", class: "checkbox", checked: !!st.secret});
            const c = st.choices || {};
            const useList = h("input", {type: "checkbox", class: "checkbox", checked: !!(st.choices && st.choices.from)});
            const from = h("input", {class: "input input-sm mono", value: c.from || "", placeholder: "{{copies}}", "aria-label": "List variable", spellcheck: "false"});
            const path = h("input", {class: "input input-sm mono", value: c.path || "", placeholder: "path in it (optional)", "aria-label": "Path to the list", spellcheck: "false"});
            const labelPath = h("input", {class: "input input-sm mono", value: c.labelPath || "", placeholder: "name", "aria-label": "Field to show", spellcheck: "false"});
            const valuePath = h("input", {class: "input input-sm mono", value: c.valuePath || "", placeholder: "id", "aria-label": "Field to save", spellcheck: "false"});
            const listBox = h("div", {class: "flow-input-listcfg"},
                labelled("List", h("div", {class: "flow-pair"}, from, path), "A variable an earlier step saved that holds a JSON list, such as the copies of a book to choose from."),
                h("div", {class: "flow-two"}, labelled("Show", labelPath, "Field of each item to show"), labelled("Save", valuePath, "Field of the chosen item to save (empty: the whole item)")));
            const sync = () => {
                st.label = label.value.trim() || undefined;
                st.var = v.value.trim();
                st.saveTo = save.value;
                st.secret = secret.checked || undefined;
                listBox.hidden = !useList.checked;
                st.choices = useList.checked ? {from: from.value.trim(), path: path.value.trim() || undefined, labelPath: labelPath.value.trim() || undefined, valuePath: valuePath.value.trim() || undefined} : undefined;
                nameIn.placeholder = stepLabel(Object.assign({}, st, {name: ""}));
            };
            [label, v, from, path, labelPath, valuePath].forEach(x => x.addEventListener("input", sync));
            [save, secret, useList].forEach(x => x.addEventListener("change", sync));
            sync();
            return [
                labelled("Ask for", label, "The flow pauses here until you type a value or pick one."),
                labelled("Save it as", h("div", {class: "flow-pair"}, v, save)),
                h("label", {class: "dlg-choice"}, secret, h("span", {text: "Hide what I type (a password or code)"})),
                h("label", {class: "dlg-choice"}, useList, h("span", {text: "Choose from a list instead of typing"})),
                listBox,
            ];
        }

        // the "Then" rules of a step: where to go when a field (a oneof
        // case) came back, or the call failed with a status
        function branchSection(st, i, dl) {
            st.branches = Array.isArray(st.branches) ? st.branches : [];
            const listEl = h("div", {class: "flow-branches"});
            function brRow(b) {
                b.when = b.when || {};
                b.then = b.then || {};
                const kind = h("select", {class: "select input-sm", "aria-label": "When"},
                    h("option", {value: "field", text: "if the response has"}),
                    h("option", {value: "code", text: "if it fails with status"}),
                    h("option", {value: "error", text: "if it fails"}));
                kind.value = b.when.error ? "error" : b.when.code ? "code" : "field";
                const val = h("input", {class: "input input-sm mono", value: b.when.field || b.when.code || "", spellcheck: "false", "aria-label": "Field or status"});
                const then = h("select", {class: "select input-sm", "aria-label": "Then"},
                    h("optgroup", {label: "Go to"}, steps.map((x, j) => h("option", {value: "goto:" + x.id, text: (j + 1) + ". " + stepLabel(x)}))),
                    h("optgroup", {label: "End the flow"},
                        h("option", {value: "end:outcome", text: "end with an outcome"}),
                        h("option", {value: "end:success", text: "end: done"}),
                        h("option", {value: "end:fail", text: "end: failed"})));
                then.value = b.then.goto ? "goto:" + b.then.goto : "end:" + (b.then.end || "outcome");
                if (b.then.goto && !steps.some(x => x.id === b.then.goto)) {
                    then.appendChild(h("option", {value: "goto:" + b.then.goto, text: "a removed step", selected: true}));
                }
                const label = h("input", {class: "input input-sm", value: b.then.label || "", placeholder: "Access denied", "aria-label": "Outcome"});
                const detail = h("input", {class: "input input-sm mono", value: b.then.detailPath || "", list: dl.id, placeholder: "field to show (optional)", "aria-label": "Field to show with the outcome", spellcheck: "false"});
                const del = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Remove", "data-tooltip": "Remove"}, icon("x", 14));
                const outBox = h("div", {class: "flow-ex-sub"}, label, detail);
                const sync = () => {
                    val.hidden = kind.value === "error";
                    val.setAttribute("list", kind.value === "code" ? (st.type === "upload" ? statusList.id : codesList.id) : dl.id);
                    val.placeholder = kind.value === "code" ? (st.type === "upload" ? "403" : "ALREADY_EXISTS") : "waiting";
                    b.when = kind.value === "error" ? {error: true} : kind.value === "code" ? {code: val.value.trim().toUpperCase()} : {field: val.value.trim()};
                    const [k, rest] = [then.value.slice(0, then.value.indexOf(":")), then.value.slice(then.value.indexOf(":") + 1)];
                    b.then = k === "goto" ? {goto: rest} : {end: rest};
                    if (rest === "outcome" && k === "end") {
                        b.then.label = label.value.trim() || undefined;
                        b.then.detailPath = detail.value.trim() || undefined;
                    }
                    outBox.hidden = !(k === "end" && rest === "outcome");
                };
                [kind, then].forEach(x => x.addEventListener("change", sync));
                [val, label, detail].forEach(x => x.addEventListener("input", sync));
                sync();
                const el = h("div", {class: "flow-ex-item"}, h("div", {class: "flow-branch-row"}, kind, val, h("span", {class: "muted text-sm", text: "→"}), then, del), outBox);
                del.addEventListener("click", () => {
                    st.branches.splice(st.branches.indexOf(b), 1);
                    el.remove();
                });
                return el;
            }
            st.branches.forEach(b => listEl.appendChild(brRow(b)));
            const add = h("button", {type: "button", class: "btn btn-ghost btn-xs md-add"}, icon("plus", 14), "Add a branch");
            add.addEventListener("click", () => {
                const b = {when: {field: ""}, then: {end: "outcome"}};
                st.branches.push(b);
                const el = brRow(b);
                listEl.appendChild(el);
                qs("input", el).focus();
            });
            return h("div", {class: "flow-extract-wrap"},
                h("h3", {class: "md-title", text: "Then go"}),
                h("p", {class: "muted text-sm", text: "The first branch that matches decides. Otherwise the flow goes to the next step, or stops if this one failed. " +
                    "A response field is set when that case of a oneof came back."}),
                listEl, add, codesList, statusList);
        }

        const refreshCheck = h("input", {type: "checkbox", class: "checkbox", checked: !!item.flow.offerOnUnauthenticated});
        const refreshBox = h("label", {class: "dlg-choice"}, refreshCheck,
            h("span", null, "Offer this flow when a request fails with UNAUTHENTICATED",
                h("span", {class: "dlg-hint", text: "For a flow that gets a new access token: the error then has a button to run it and send the request again."})));

        function render() {
            areas.clear();
            list.replaceChildren(...steps.map((st, i) => stepCard(st, i)));
            if (!steps.length) {
                list.appendChild(h("p", {class: "muted text-sm flow-empty", text: "No steps yet. Add an RPC call or a passkey flow below."}));
            }
        }

        // keeps the JSON typed so far when the cards are drawn again
        function syncAreas() {
            areas.forEach((ta, st) => {
                try {
                    st.request.data = JSON.parse(ta.value.trim() || "{}");
                } catch (e) {
                    // left as typed until saving reports it
                }
            });
        }

        function move(i, d) {
            syncAreas();
            const j = i + d;
            if (j < 0 || j >= steps.length) {
                return;
            }
            [steps[i], steps[j]] = [steps[j], steps[i]];
            render();
        }

        function stepCard(st, i) {
            const nameIn = h("input", {class: "input input-sm flow-step-name", placeholder: stepLabel(Object.assign({}, st, {name: ""})), value: st.name || "", "aria-label": "Step name"});
            nameIn.addEventListener("input", () => {
                st.name = nameIn.value.trim() || undefined;
            });
            const btn = (ic, label, fn, disabled) => {
                const b = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": label, "data-tooltip": label, disabled: !!disabled}, icon(ic, 13));
                b.addEventListener("click", fn);
                return b;
            };
            const head = h("div", {class: "flow-step-head"},
                h("span", {class: "flow-step-num", text: String(i + 1)}),
                h("span", {class: "badge badge-secondary", text: {passkey: "passkey", input: "ask", file: "file", upload: "upload"}[st.type] || "rpc"}),
                nameIn,
                btn("arrow-up", "Move up", () => move(i, -1), i === 0),
                btn("arrow-down", "Move down", () => move(i, 1), i === steps.length - 1),
                btn("trash", "Remove step", () => {
                    syncAreas();
                    steps.splice(i, 1);
                    render();
                }));

            const dl = h("datalist", {id: "gu-flow-paths-" + (++flowSeq)});
            async function refreshPaths() {
                if (st.type === "file" || st.type === "upload") {
                    const fields = st.type === "file" ? FILE_FIELDS : {status: "such as 200", body: "the answer", ETag: "header", Location: "header"};
                    dl.replaceChildren(...Object.keys(fields).map(k => h("option", {value: k, text: fields[k]})));
                    return;
                }
                let svc = st.service;
                let m = st.method;
                if (st.type === "passkey") {
                    const pf = passkeyFlowFor(st);
                    svc = pf && pf.flow && pf.flow.finish ? pf.flow.finish.service : "";
                    m = pf && pf.flow && pf.flow.finish ? pf.flow.finish.method : "";
                }
                if (!svc || !hasMethod(svc, m)) {
                    dl.replaceChildren();
                    return;
                }
                try {
                    const schema = await methodSchema(svc, m);
                    dl.replaceChildren(...schemaLeaves(schema, schema.responseType, true).map(l => h("option", {value: l.path, text: leafLabel(l)})));
                } catch (e) {
                    dl.replaceChildren();
                }
            }

            const body = h("div", {class: "flow-step-body"});
            if (st.type === "input") {
                body.append(...inputStepFields(st, nameIn));
            } else if (st.type === "file") {
                body.append(...fileStepFields(st, nameIn));
            } else if (st.type === "upload") {
                body.append(...uploadStepFields(st));
            } else if (st.type === "passkey") {
                const sel = h("select", {class: "select input-sm"},
                    h("option", {value: "", text: flows.length ? "Choose a passkey flow…" : "No passkey flows yet"}),
                    flows.map(x => h("option", {value: String(x.id), text: x.name + " (" + flowKindLabel(x.kind) + ")", selected: x.id === st.passkeyFlowId})));
                if (!passkeyFlowFor(st) && st.passkeyFlow) {
                    sel.appendChild(h("option", {value: "", text: st.passkeyFlow + " (missing)", selected: true}));
                }
                sel.addEventListener("change", () => {
                    st.passkeyFlowId = Number(sel.value) || 0;
                    delete st.passkeyFlow;
                    refreshPaths();
                });
                body.appendChild(labelled("Passkey flow", sel, passkeysAvailable()
                    ? "Runs the whole flow. Values can be saved from its finish response."
                    : "Passkey flows need grpcui's database."));
            } else {
                st.request = st.request || {data: {}};
                st.request.metadata = (st.request.metadata || []).map(m => ({name: m.name || "", value: m.value || "", enabled: m.enabled !== false}));
                const msel = h("select", {class: "select input-sm"}, methodOptions(st.service ? st.service + "/" + st.method : ""));
                if (st.service && !hasMethod(st.service, st.method)) {
                    msel.appendChild(h("option", {value: st.service + "/" + st.method, text: st.service + "/" + st.method + " (missing)", selected: true}));
                }
                const ta = jsonArea(st.request.data, 5);
                areas.set(st, ta);
                // fills request fields named like a variable an earlier step
                // makes with that {{variable}}
                const fillFromEarlier = async (quiet) => {
                    if (!st.service || !hasMethod(st.service, st.method)) {
                        return;
                    }
                    let data;
                    try {
                        data = JSON.parse(ta.value.trim() || "{}");
                    } catch (e) {
                        if (!quiet) {
                            toast("Fix the request JSON first", {variant: "error", description: e.message});
                        }
                        return;
                    }
                    const schema = await methodSchema(st.service, st.method);
                    const filled = inferRequest(schema, data, varsBefore(st));
                    if (filled.count) {
                        ta.value = JSON.stringify(filled.data, null, 2);
                        ta.dispatchEvent(new Event("input"));
                    }
                    if (!quiet) {
                        toast(filled.count ? "Filled " + plural(filled.count, "field") + " from earlier steps" : "No request field matches a variable from an earlier step");
                    }
                };
                msel.addEventListener("change", () => {
                    const sm = splitMethod(msel.value);
                    st.service = sm.service;
                    st.method = sm.method;
                    nameIn.placeholder = stepLabel(Object.assign({}, st, {name: ""}));
                    refreshPaths();
                    fillFromEarlier(true).catch(() => {});
                });
                const fillBtn = h("button", {type: "button", class: "btn btn-ghost btn-xs", "data-tooltip": "Use {{variables}} from earlier steps in request fields with the same names"}, icon("wand", 12), "Fill from earlier steps");
                fillBtn.addEventListener("click", () => fillFromEarlier(false).catch(e => toast("Couldn't fill the request", {variant: "error", description: e.message})));
                const useCurrent = h("button", {type: "button", class: "btn btn-ghost btn-xs"}, icon("copy", 12), "Use the current request");
                useCurrent.disabled = !state.service || !state.schemaReady;
                useCurrent.addEventListener("click", () => {
                    syncAreas();
                    Object.assign(st, newRpcStep(true), {name: st.name, extract: st.extract, onError: st.onError});
                    render();
                });
                const md = metadataEditor(st.request.metadata, () => {});
                const mdBox = h("details", {class: "flow-md", open: st.request.metadata.length > 0},
                    h("summary", {text: "Headers for this step"}),
                    h("p", {class: "muted text-sm", text: "Inherited metadata (global, package, service and method) is sent too."}),
                    md);
                const cont = h("input", {type: "checkbox", class: "checkbox", checked: st.onError === "continue"});
                cont.addEventListener("change", () => {
                    st.onError = cont.checked ? "continue" : undefined;
                });
                body.append(
                    labelled("Method", msel),
                    h("div", {class: "dlg-field"}, h("div", {class: "flow-req-head"}, h("span", {class: "dlg-label", text: "Request"}),
                        h("div", {class: "gu-spacer"}), builtinPicker(ta), fillBtn, useCurrent), ta),
                    mdBox,
                    h("label", {class: "dlg-choice"}, cont, h("span", {text: "Keep going if this step fails"})));
            }

            st.extract = Array.isArray(st.extract) ? st.extract : [];
            const exList = h("div", {class: "flow-extract"});
            function exRow(ex) {
                const v = h("input", {class: "input input-sm mono", placeholder: "variable", value: ex.var || "", "aria-label": "Variable name", spellcheck: "false"});
                const from = h("select", {class: "select input-sm", "aria-label": "Take the value from"},
                    h("option", {value: "response", text: st.type === "file" ? "file detail" : "response field"}),
                    st.type === "file" ? null : h("option", {value: "header", text: "header"}),
                    st.type === "file" || st.type === "upload" ? null : h("option", {value: "trailer", text: "trailer"}));
                from.value = ex.from || "response";
                const path = h("input", {class: "input input-sm mono", value: ex.path || "", list: dl.id, "aria-label": "Field path or header name", spellcheck: "false"});
                const setPh = () => {
                    path.placeholder = from.value !== "response" ? (st.type === "upload" ? "ETag" : "header name") : st.type === "file" ? "size" : st.type === "upload" ? "status" : "field.path (empty: whole message)";
                };
                setPh();
                const save = h("select", {class: "select input-sm", "aria-label": "Save it to"},
                    h("option", {value: "env", text: "→ selected environment"}),
                    h("option", {value: "global", text: "→ globals"}),
                    h("option", {value: "flow", text: "→ this run only"}));
                // no saveTo means this run only, as when the flow runs
                save.value = ex.saveTo || "flow";
                const del = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Remove", "data-tooltip": "Remove"}, icon("x", 14));
                const hdr = h("select", {class: "select input-sm", "aria-label": "Also send it as a header"},
                    h("option", {value: "", text: "not sent as a header"}),
                    h("option", {value: "bearer", text: "send as authorization: Bearer …"}),
                    h("option", {value: "named", text: "send as a header named…"}));
                const isBearer = !!ex.header && ex.header.toLowerCase() === "authorization" && ex.prefix === "Bearer ";
                const hdrName = h("input", {class: "input input-sm mono", placeholder: "header name", value: ex.header && !isBearer ? ex.header : "", "aria-label": "Header name", spellcheck: "false"});
                // text sent before the value, such as "Key " (keep its space)
                const hdrPrefix = h("input", {class: "input input-sm mono", placeholder: "prefix (optional)", value: ex.header && !isBearer ? ex.prefix || "" : "", "aria-label": "Text before the value", spellcheck: "false"});
                hdr.value = !ex.header ? "" : isBearer ? "bearer" : "named";
                const hdrHint = h("span", {class: "muted text-sm", text: "Sent with every later call, through global metadata"});
                const syncHdr = () => {
                    hdrName.hidden = hdrPrefix.hidden = hdr.value !== "named";
                    hdrHint.hidden = !hdr.value;
                    if (hdr.value === "bearer") {
                        ex.header = "authorization";
                        ex.prefix = "Bearer ";
                    } else if (hdr.value === "named") {
                        ex.header = hdrName.value.trim();
                        ex.prefix = hdrPrefix.value;
                    } else {
                        delete ex.header;
                        delete ex.prefix;
                    }
                };
                hdr.addEventListener("change", () => {
                    syncHdr();
                    if (!hdrName.hidden) {
                        hdrName.focus();
                    }
                });
                hdrName.addEventListener("input", syncHdr);
                hdrPrefix.addEventListener("input", syncHdr);
                hdrName.hidden = hdrPrefix.hidden = hdr.value !== "named";
                hdrHint.hidden = !hdr.value;
                const el = h("div", {class: "flow-ex-item"}, h("div", {class: "flow-ex-row"}, v, from, path, save, del),
                    h("div", {class: "flow-ex-sub"}, hdr, hdrName, hdrPrefix, hdrHint));
                v.addEventListener("input", () => {
                    ex.var = v.value.trim();
                });
                from.addEventListener("change", () => {
                    ex.from = from.value;
                    setPh();
                });
                path.addEventListener("input", () => {
                    ex.path = path.value.trim();
                });
                // a field picked without a variable name names the variable
                path.addEventListener("change", () => {
                    if (!v.value.trim() && from.value === "response" && ex.path) {
                        v.value = ex.var = varNameFor(ex.path);
                    }
                });
                save.addEventListener("change", () => {
                    ex.saveTo = save.value;
                });
                del.addEventListener("click", () => {
                    st.extract.splice(st.extract.indexOf(ex), 1);
                    el.remove();
                });
                return el;
            }
            st.extract.forEach(ex => exList.appendChild(exRow(ex)));
            const addEx = h("button", {type: "button", class: "btn btn-ghost btn-xs md-add"}, icon("plus", 14), "Save a value as a variable");
            addEx.addEventListener("click", () => {
                const ex = {var: "", from: st.type === "upload" ? "header" : "response", path: "", saveTo: st.type === "file" || st.type === "upload" ? "flow" : "env"};
                st.extract.push(ex);
                const el = exRow(ex);
                exList.appendChild(el);
                qs("input", el).focus();
            });
            refreshPaths();
            return h("div", {class: "flow-step card"}, head, body,
                h("div", {class: "flow-extract-wrap"}, h("h3", {class: "md-title", text: st.type === "input" ? "Then also save" : "Then save"}),
                    st.type === "input" ? h("p", {class: "muted text-sm flow-input-extra", text: "For a choice from a list: other fields of the chosen item, such as its name."}) : null,
                    exList, addEx, dl),
                branchSection(st, i, dl));
        }

        const addRpc = h("button", {type: "button", class: "btn btn-outline btn-xs"}, icon("plus", 13), "RPC call");
        addRpc.addEventListener("click", () => {
            syncAreas();
            steps.push(Object.assign(newRpcStep(steps.length === 0), {id: newStepId()}));
            render();
        });
        const addPk = h("button", {type: "button", class: "btn btn-outline btn-xs", disabled: !passkeysAvailable()}, icon("key", 13), "Passkey flow");
        addPk.addEventListener("click", () => {
            syncAreas();
            steps.push({id: newStepId(), type: "passkey", passkeyFlowId: flows.length === 1 ? flows[0].id : 0, extract: []});
            render();
        });
        const addAsk = h("button", {type: "button", class: "btn btn-outline btn-xs"}, icon("pencil", 13), "Ask the user");
        addAsk.addEventListener("click", () => {
            syncAreas();
            steps.push({id: newStepId(), type: "input", var: "", label: "", saveTo: "flow", extract: []});
            render();
        });
        const addFile = h("button", {type: "button", class: "btn btn-outline btn-xs", disabled: !uploadURI}, icon("plus", 13), "Choose a file");
        addFile.addEventListener("click", () => {
            syncAreas();
            const ex = (name, path) => ({var: name, from: "response", path: path, saveTo: "flow"});
            steps.push({id: newStepId(), type: "file", extract: [ex("fileName", "name"), ex("fileSize", "size"), ex("fileType", "type")]});
            render();
        });
        const addUpload = h("button", {type: "button", class: "btn btn-outline btn-xs", disabled: !uploadURI}, icon("upload", 13), "Upload");
        addUpload.addEventListener("click", () => {
            syncAreas();
            const files = steps.filter(x => x.type === "file");
            steps.push({id: newStepId(), type: "upload", method: "PUT", url: "", file: files.length ? files[files.length - 1].id : "", extract: []});
            render();
        });
        render();

        return openFormDialog({
            title: item.id ? "Edit flow" : "New flow",
            description: "Steps run in order, unless a branch says otherwise. Use {{name}} in a request or header for a variable, including one an earlier step saved.",
            className: "dialog-wide flow-editor",
            body: [nameF.el, genBox, list, h("div", {class: "flow-add"}, h("span", {class: "muted text-sm", text: "Add a step:"}), addRpc, addPk, addAsk, addFile, addUpload),
                uploadURI ? null : h("p", {class: "muted text-sm", text: "This grpcui doesn't allow uploads. See its -upload-host argument."}),
                refreshBox],
            submitLabel: "Save",
            onSubmit: async () => {
                const name = nameF.input.value.trim();
                if (!name) {
                    throw new Error("Give the flow a name.");
                }
                const out = steps.map((st, i) => {
                    const n = "Step " + (i + 1);
                    const extract = (st.extract || []).filter(ex => ex.var || ex.path).map(ex => {
                        if (!ex.var) {
                            throw new Error(n + ": every saved value needs a variable name.");
                        }
                        if (/[{}\s]/.test(ex.var)) {
                            throw new Error(n + ": “" + ex.var + "” can't be a variable name (no spaces or braces).");
                        }
                        if (ex.from && ex.from !== "response" && !ex.path) {
                            throw new Error(n + ": say which " + ex.from + " to save into {{" + ex.var + "}}.");
                        }
                        const o = {var: ex.var, from: ex.from || "response", path: ex.path || "", saveTo: ex.saveTo || "flow"};
                        if (ex.header && ex.header.trim()) {
                            o.header = ex.header.trim();
                            if (ex.prefix) {
                                o.prefix = ex.prefix;
                            }
                        }
                        return o;
                    });
                    const base = {id: st.id, type: st.type, extract: extract};
                    const branches = (st.branches || []).map((b, j) => {
                        const bn = n + ", branch " + (j + 1);
                        const w = b.when || {};
                        const t = b.then || {};
                        if (!w.error && !w.code && !w.field) {
                            throw new Error(bn + ": say which field or status it is for.");
                        }
                        if (t.goto && !steps.some(x => x.id === t.goto)) {
                            throw new Error(bn + ": it goes to a step that was removed.");
                        }
                        const o = {when: w.error ? {error: true} : w.code ? {code: w.code} : {field: w.field}, then: t.goto ? {goto: t.goto} : {end: t.end || "outcome"}};
                        if (o.then.end === "outcome") {
                            if (t.label) {
                                o.then.label = t.label;
                            }
                            if (t.detailPath) {
                                o.then.detailPath = t.detailPath;
                            }
                        }
                        return o;
                    });
                    if (branches.length) {
                        base.branches = branches;
                    }
                    if (st.name) {
                        base.name = st.name;
                    }
                    if (st.onError === "continue") {
                        base.onError = "continue";
                    }
                    if (st.type === "input") {
                        if (!st.var) {
                            throw new Error(n + ": say which variable the answer is saved as.");
                        }
                        if (/[{}\s]/.test(st.var)) {
                            throw new Error(n + ": “" + st.var + "” can't be a variable name (no spaces or braces).");
                        }
                        base.var = st.var;
                        base.saveTo = st.saveTo || "flow";
                        if (st.label) {
                            base.label = st.label;
                        }
                        if (st.secret) {
                            base.secret = true;
                        }
                        if (st.choices) {
                            if (!st.choices.from) {
                                throw new Error(n + ": say which variable holds the list to choose from.");
                            }
                            base.choices = JSON.parse(JSON.stringify(st.choices));
                        }
                        return base;
                    }
                    if (st.type === "file") {
                        if (st.label) {
                            base.label = st.label;
                        }
                        return base;
                    }
                    if (st.type === "upload") {
                        if (!steps.some(x => x.type === "file" && x.id === st.file)) {
                            throw new Error(n + ": choose the step that asks for the file.");
                        }
                        if (!st.url) {
                            throw new Error(n + ": say where to send the file.");
                        }
                        Object.assign(base, {file: st.file, method: st.method || "PUT", url: st.url});
                        if (st.headersFrom) {
                            base.headersFrom = st.headersFrom;
                        }
                        const own = (st.headers || []).filter(m => m.name && m.name.trim())
                            .map(m => ({name: m.name.trim(), value: m.value || "", enabled: m.enabled !== false}));
                        if (own.length) {
                            base.headers = own;
                        }
                        return base;
                    }
                    if (st.type === "passkey") {
                        if (!st.passkeyFlowId && !st.passkeyFlow) {
                            throw new Error(n + ": choose a passkey flow.");
                        }
                        if (st.passkeyFlowId) {
                            base.passkeyFlowId = st.passkeyFlowId;
                        } else {
                            base.passkeyFlow = st.passkeyFlow;
                        }
                        return base;
                    }
                    if (!st.service || !st.method) {
                        throw new Error(n + ": choose a method.");
                    }
                    const data = parseArea(areas.get(st), n + " request");
                    const md = (st.request.metadata || []).filter(m => m.name && m.name.trim())
                        .map(m => ({name: m.name.trim(), value: m.value || "", enabled: m.enabled !== false}));
                    const req = {data: data};
                    if (md.length) {
                        req.metadata = md;
                    }
                    if (st.request.timeout_secs) {
                        // not editable here, but kept for flows imported or written by hand
                        req.timeout_secs = st.request.timeout_secs;
                    }
                    return Object.assign(base, {service: st.service, method: st.method, request: req});
                });
                const seen = new Set();
                const generate = gens.filter(g => g.var || (g.value && g.value.trim())).map(g => {
                    if (!g.var) {
                        throw new Error("Every generated value needs a name.");
                    }
                    if (/[{}\s]/.test(g.var)) {
                        throw new Error("“" + g.var + "” can't be a variable name (no spaces or braces).");
                    }
                    if (seen.has(g.var)) {
                        throw new Error("{{" + g.var + "}} is generated twice.");
                    }
                    seen.add(g.var);
                    if (!g.value || !g.value.trim()) {
                        throw new Error("Say how to make {{" + g.var + "}}, for example {{$uuid}}.");
                    }
                    return {var: g.var, value: g.value, saveTo: g.saveTo || "flow"};
                });
                const body = {name: name, flow: {steps: out}};
                if (generate.length) {
                    body.flow.generate = generate;
                }
                if (refreshCheck.checked) {
                    body.flow.offerOnUnauthenticated = true;
                }
                const saved = item.id ? await rpcFlowStore.update(item.id, body) : await rpcFlowStore.create(body);
                await reloadRpcFlows();
                toast("Saved “" + saved.name + "”", {variant: "success"});
            },
        });
    }

    // ----- the Flows sheet -----

    function renderRpcFlowsSheet() {
        const v = rpcFlowsView;
        if (!v) {
            return;
        }
        const items = rpcFlows.map(x => {
            const run = h("button", {type: "button", class: "btn btn-outline btn-xs"}, icon("play", 12), "Run");
            const edit = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Edit " + x.name, "data-tooltip": "Edit"}, icon("pencil", 13));
            const dup = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Duplicate " + x.name, "data-tooltip": "Duplicate"}, icon("copy", 13));
            const del = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Delete " + x.name, "data-tooltip": "Delete"}, icon("trash", 14));
            run.addEventListener("click", () => runRpcFlow(x));
            edit.addEventListener("click", () => openRpcFlowEditor(x));
            dup.addEventListener("click", async () => {
                try {
                    const taken = new Set(rpcFlows.map(f => f.name));
                    let n = 2;
                    while (taken.has(x.name + " (" + n + ")")) {
                        n++;
                    }
                    await rpcFlowStore.create({name: x.name + " (" + n + ")", flow: x.flow});
                    await reloadRpcFlows();
                } catch (e) {
                    toast("Couldn't duplicate the flow", {variant: "error", description: e.message});
                }
            });
            del.addEventListener("click", async () => {
                const ok = await confirmDialog({
                    title: "Delete “" + x.name + "”?",
                    description: "Variables it saved are kept.",
                    confirmLabel: "Delete",
                    destructive: true,
                });
                if (ok) {
                    try {
                        await rpcFlowStore.remove(x.id);
                        await reloadRpcFlows();
                    } catch (e) {
                        toast("Couldn't delete the flow", {variant: "error", description: e.message});
                    }
                }
            });
            const steps = (x.flow && x.flow.steps) || [];
            return h("div", {class: "saved-item pk-item"},
                h("div", {class: "saved-main"},
                    h("div", {class: "saved-name"}, x.name, " ", h("span", {class: "badge badge-secondary", text: plural(steps.length, "step")})),
                    h("div", {class: "saved-meta mono", text: steps.map(st => st.name || {passkey: "passkey", input: "ask", file: "file", upload: "upload"}[st.type] || st.method).join(" → ") || "no steps"})),
                h("div", {class: "hist-actions"}, run, edit, dup, del));
        });
        v.list.replaceChildren(...(items.length ? items : [h("p", {class: "muted text-sm",
            text: "No flows yet. A flow calls RPCs one after another and passes values between them, such as logging in and saving the access token into a variable that your requests' headers use."})]));
    }

    function openRpcFlowsSheet() {
        const listEl = h("div", {class: "saved-list"});
        const fileInput = h("input", {type: "file", accept: "application/json,.json", class: "sr-only", tabindex: "-1", "aria-hidden": "true"});
        const importBtn = h("button", {type: "button", class: "btn btn-outline btn-sm"}, icon("upload", 14), "Import");
        const exportBtn = h("button", {type: "button", class: "btn btn-outline btn-sm"}, icon("download", 14), "Export…");
        const newBtn = h("button", {type: "button", class: "btn btn-primary btn-sm"}, icon("plus", 14), "New flow");
        openSheet({
            title: "Flows",
            description: (rpcFlowStore.remote ? "Kept in grpcui's database on this computer." : "Kept in this browser.") +
                " A flow chains RPC calls and saves values from their responses as {{variables}}.",
            body: [listEl, fileInput],
            footer: [importBtn, exportBtn, h("div", {class: "gu-spacer"}), newBtn],
            onClose: () => {
                rpcFlowsView = null;
            },
        });
        rpcFlowsView = {list: listEl};
        importBtn.addEventListener("click", () => fileInput.click());
        fileInput.addEventListener("change", () => {
            const file = fileInput.files && fileInput.files[0];
            fileInput.value = "";
            if (file) {
                importSavedFile(file);
            }
        });
        exportBtn.addEventListener("click", () => openExportDialog({rpcFlows: true, passkeyFlows: true}));
        newBtn.addEventListener("click", () => openRpcFlowEditor({name: "", flow: {steps: state.service && state.schemaReady ? [newRpcStep(true)] : []}}));
        renderRpcFlowsSheet();
        reloadRpcFlows();
    }

    if (flowsBtn) {
        flowsBtn.addEventListener("click", openRpcFlowsSheet);
    }
    reloadRpcFlows();

    // ---------------------------------------------------------------------
    // Start up
    // ---------------------------------------------------------------------

    const reqTabs = createTabs(qs("#gu-req-tabs"), qs("#gu-req-body"), {
        beforeChange: () => onlyIfValid(),
    });

    document.addEventListener("keydown", e => {
        const mod = IS_MAC ? e.metaKey : e.ctrlKey;
        if (mod && e.key === "Enter") {
            if (document.querySelector("dialog[open]")) {
                return;
            }
            e.preventDefault();
            invoke();
        } else if (mod && !e.shiftKey && (e.key === "s" || e.key === "S")) {
            if (document.querySelector("dialog[open]")) {
                return;
            }
            e.preventDefault();
            saveCurrentRequest();
        } else if (mod && (e.key === "k" || e.key === "K")) {
            if (document.querySelector("dialog[open]")) {
                return;
            }
            e.preventDefault();
            focusSearch();
        }
    }, true);

    function initialSelection() {
        const params = new URLSearchParams(window.location.search || "");
        const svcCandidates = [params.get("serviceName"), storage.get(KEYS.service), serviceNames[0]];
        const svc = svcCandidates.find(hasService) || null;
        if (!svc) {
            return null;
        }
        const methods = services[svc];
        const mCandidates = [params.get("methodName"), storage.get(KEYS.method), methods.length ? methods[0].name : null];
        const method = mCandidates.find(m => hasMethod(svc, m)) || null;
        return method ? {service: svc, method: method} : null;
    }


    // ---------------------------------------------------------------------
    // Reloading the schema
    //
    // Asks the server to load the schema again (after the gRPC server is
    // redeployed, or proto files change) and shows the result without
    // reloading the page. The selected method keeps its request when it still
    // fits, and a live call keeps running.
    // ---------------------------------------------------------------------

    function showNoMethods() {
        state.service = null;
        state.method = null;
        state.schema = null;
        state.schemaReady = false;
        setInvokeEnabled(false);
        renderBreadcrumb();
        els.methodCard.replaceChildren();
        renderMetadataSection();
        updateFormTools();
        els.form.replaceChildren(h("div", {class: "gu-empty"}, icon("server", 28),
            h("p", {class: "gu-empty-title", text: serverState === "down" ? "Waiting for the server" : "No methods to show"}),
            h("p", {class: "gu-empty-desc", text: serverState === "down"
                ? "Can't reach " + target + " yet. Its methods will show here once it's up."
                : "The server didn't report any services."})));
    }

    const methodNames = () => new Set(serviceNames.flatMap(svc => services[svc].map(m => svc + "." + m.name)));

    // Loads the selected method's schema again, keeping the request if it
    // still fits.
    function refreshSelectedMethod() {
        const svc = state.service;
        const method = state.method;
        const keep = JSON.parse(JSON.stringify(state.request === undefined ? null : state.request));
        renderBreadcrumb();
        renderMethodCard();
        renderMetadataSection();
        state.schemaReady = false;
        setInvokeEnabled(false);
        const seq = ++state.loadSeq;
        return api(metadataURI + "?method=" + encodeURIComponent(svc + "." + method)).then(schema => {
            if (seq !== state.loadSeq) {
                return true;
            }
            buildRequestForm(schema);
            if (keep === null) {
                return true;
            }
            updateJSONRequest(keep);
            try {
                validateJSON();
                return true;
            } catch (e) {
                // the form still has the defaults; show those
                updateJSONRequest(state.request);
                return false;
            }
        });
    }

    let reloading = false;

    // reloadSchema shows a new schema: by default it asks the server to load
    // the schema again; with auto set, it fetches the schema the server
    // already loaded (after the server came up), and only says so when
    // something changed.
    async function reloadSchema(auto) {
        if (reloading || (auto ? !cfg.schemaURI : !cfg.reloadURI)) {
            return;
        }
        reloading = true;
        if (cfg.reloadURI) {
            els.reload.disabled = true;
            els.reload.replaceChildren(icon("refresh", 16, "spin"));
        }
        try {
            const before = methodNames();
            const next = auto ? await api(cfg.schemaURI) : await api(cfg.reloadURI, {method: "POST", body: {}});
            applySchema(next || {});
            const after = methodNames();
            const added = [...after].filter(m => !before.has(m)).length;
            const removed = [...before].filter(m => !after.has(m)).length;
            schemaCache.clear();
            packageTree = buildPackageTree();
            renderTree();

            const parts = [];
            if (added) {
                parts.push(plural(added, "method") + " added");
            }
            if (removed) {
                parts.push(plural(removed, "method") + " removed");
            }
            let note = "";
            if (state.service && hasMethod(state.service, state.method)) {
                const kept = await refreshSelectedMethod().catch(e => {
                    els.form.replaceChildren(alertBox("destructive", "Couldn't load this method", e.message));
                    return true;
                });
                if (!kept) {
                    note = "The request didn't fit the new schema, so the form was reset.";
                }
            } else if (state.service) {
                const gone = state.service + "/" + state.method;
                stopLiveCall();
                resetResponse();
                const first = initialSelection();
                if (first) {
                    selectMethod(first.service, first.method);
                } else {
                    showNoMethods();
                }
                note = gone + " is no longer on the server.";
            } else {
                const first = initialSelection();
                if (first) {
                    selectMethod(first.service, first.method);
                }
            }
            const summary = (parts.length ? parts.join(", ") : "No methods added or removed") + "." + (note ? "\n" + note : "");
            if (!auto || parts.length || note) {
                toast(auto ? "Schema updated from the server" : "Schema reloaded", {description: summary});
            }
        } catch (e) {
            if (debug) {
                console.trace(e);
            }
            if (!auto) {
                toast("Couldn't reload the schema", {variant: "error", description: e.message});
            }
            throw e;
        } finally {
            reloading = false;
            if (cfg.reloadURI) {
                els.reload.disabled = false;
                els.reload.replaceChildren(icon("refresh", 16));
            }
        }
    }

    // ---------------------------------------------------------------------
    // Assistant
    //
    // With -mcp, an AI assistant can call methods. Those that the user hasn't
    // allowed before wait here for an answer, in a card that isn't a dialog:
    // it must not take the focus from someone who is typing, or their next
    // Enter would answer it. What the assistant and the server wrote is shown
    // as text, exactly as it was received. With -mcp-allow-all, none wait.
    // ---------------------------------------------------------------------

    const ASK_DELAY_MS = 600; // clicks right after a card shows up weren't meant for it
    const NOTIFY_KEY = "grpcui-assistant-notify";
    let assistant = null; // the last state from the server
    let assistantView = null; // the open sheet: {render}
    let ask = null; // the card: {el, id, shownAt, tick, ...}
    const answered = new Set(); // ids of calls answered in this page
    const settled = new Set(); // those of which the server has the answer
    let assistantOnline = false; // whether the event stream is connected
    const notified = new Set();

    const envLabel = name => name ? showHidden(name) : "No environment";

    async function refreshAssistantNow() {
        const state = await api(assistantURI + "/state");
        // it may have been made before an answer arrived
        state.approvals = state.approvals.filter(ap => !settled.has(ap.id));
        assistant = state;
        showWaiting();
        if (assistantView) {
            assistantView.render();
        }
    }

    function showWaiting() {
        renderAsk();
        notifyWaiting();
        updateAssistantButton();
    }

    function dropWaiting(id) {
        assistant.approvals = assistant.approvals.filter(ap => ap.id !== id);
        showWaiting();
    }

    // One request at a time; a change meanwhile leads to another one. A call
    // could be waiting unseen after a failure, so that is tried again.
    let assistantRetry = 0;
    let assistantRefresh = null;
    let assistantRefreshAgain = false;
    function refreshAssistant() {
        assistantRefreshAgain = true;
        clearTimeout(assistantRetry);
        if (!assistantRefresh) {
            assistantRefresh = (async () => {
                while (assistantRefreshAgain) {
                    assistantRefreshAgain = false;
                    await refreshAssistantNow();
                }
            })().catch(e => {
                if (debug) {
                    console.trace(e);
                }
                if (ask && Date.now() > ask.expires) {
                    dropWaiting(ask.id);
                }
                if (assistantOnline || ask) {
                    assistantRetry = setTimeout(refreshAssistant, 1500);
                }
            }).finally(() => {
                assistantRefresh = null;
            });
        }
        return assistantRefresh;
    }

    function updateAssistantButton() {
        const n = assistant.approvals.length;
        const btn = qs("#gu-assistant-btn");
        const text = n ? "Assistant: " + plural(n, "request") + " waiting" : assistant.paused ? "Assistant (paused)" : assistant.allowAll ? "Assistant (all calls allowed)" : "Assistant";
        btn.setAttribute("aria-label", text);
        btn.setAttribute("data-tooltip", text);
        btn.classList.toggle("waiting", n > 0);
        btn.classList.toggle("paused", assistant.paused);
        const title = document.title.replace(/^\(\d+\) /, "");
        document.title = n ? "(" + n + ") " + title : title;
    }

    function notifyWaiting() {
        if (!document.hidden || storage.get(NOTIFY_KEY) !== "1" || !window.Notification || Notification.permission !== "granted") {
            return;
        }
        for (const ap of assistant.approvals) {
            if (!notified.has(ap.id)) {
                notified.add(ap.id);
                try {
                    // the same tag in several tabs shows only one
                    const n = new Notification("An assistant wants to " + askWants(ap).what + ": " + askWants(ap).name, {body: "It waits for your answer in grpcui.", tag: "grpcui-" + ap.id});
                    n.onclick = () => window.focus();
                } catch (e) {
                    // some browsers only let service workers do this
                }
            }
        }
    }

    // "secret:name@body:path" and so on; see mcpserver/prepare.go.
    function useText(use) {
        const strong = t => h("strong", {text: showHidden(t)});
        const mono = t => h("code", {class: "mono", text: showHidden(t)});
        const [kind, rest] = [use.slice(0, use.indexOf(":")), use.slice(use.indexOf(":") + 1)];
        if (kind === "secret" || kind === "own-secret") {
            const at = rest.indexOf("@");
            const secret = rest.slice(0, at);
            // "[name]" is what a header of the user holds
            const puts = kind !== "secret" ? ["Puts its own secret ", strong(secret)]
                : secret[0] === "[" ? ["Puts the value of your header ", strong(secret.slice(1, -1))] : ["Puts the secret ", strong(secret)];
            const place = rest.slice(at + 1);
            const where = place.slice(place.indexOf(":") + 1);
            if (place === "address:" || place === "headers:") {
                return puts.concat([place === "address:" ? " in the address of the upload" : " in the headers of the upload"]);
            }
            if (place.startsWith("header:")) {
                return puts.concat(where === "{name}" ? [" in the name of a header"]
                    : [" in the header ", mono(where)]);
            }
            return puts.concat(where ? [" in the field ", mono(where)] : [" in the message"]);
        }
        if (kind === "own-name") {
            const at = rest.indexOf("=");
            return ["Uses its ", mono("{{" + rest.slice(0, at) + "}}"), ", now ", mono(rest.slice(at + 1)), ", as the name of a field or header"];
        }
        if (kind === "header") {
            return ["Sets the header ", mono(rest)];
        }
        if (kind === "skip") {
            return ["Leaves out your header ", mono(rest)];
        }
        return [showHidden(use)];
    }

    // What the card says the assistant wants.
    function askWants(ap) {
        if (ap.kind === "file") {
            return {what: "use a file", name: showHidden(ap.file.path || ap.file.flow)};
        }
        if (ap.kind === "upload") {
            return {what: "upload a file", name: showHidden(ap.upload.origin)};
        }
        const what = ap.kind === "flow" ? "run a flow" : ap.kind !== "import" ? "call a method"
            : ap.import.every(x => x.type === "saved") ? "save a request" : "import " + plural(ap.import.length, "flow");
        const name = ap.kind === "flow" ? ap.flow.name : ap.kind === "import" ? ap.import[0].name : ap.method;
        return {what: what, name: showHidden(name)};
    }

    function askDefinition(title, text) {
        return h("details", {class: "ask-headers"},
            h("summary", null, icon("chevron-down", 14, "chevron"), title), codeBlock(showHidden(text)));
    }

    // Variables of the assistant's environment, with the values that are sent.
    // Those of secret ones only show when opened.
    function askVariables(list) {
        if (!list || !list.length) {
            return null;
        }
        return [h("div", {class: "md-title", text: "Values the assistant has saved"}), list.map(v => {
            const name = "{{" + showHidden(v.name) + "}}";
            return v.secret || v.value.length > 200 ? askDefinition(name + (v.secret ? " (secret)" : ""), v.value)
                : h("div", {class: "text-sm ask-use"}, h("code", {class: "mono", text: name}), " is ", h("span", {class: "mono", text: showHidden(v.value)}));
        })];
    }

    // The part of the card that says what a run of a flow does.
    function askFlowBody(ap) {
        const f = ap.flow;
        const names = list => list.map(n => "{{" + showHidden(n) + "}}").join(", ");
        const list = (title, items) => [h("div", {class: "md-title", text: title}), h("ul", {class: "ask-list"}, items.map(x => h("li", null, x)))];
        return [
            h("div", {class: "ask-method", text: showHidden(f.name)}),
            h("div", {class: "ask-badges"},
                h("span", {class: "badge " + (ap.environment ? "badge-secondary" : "badge-outline"), text: envLabel(ap.environment)}),
                h("span", {class: "badge badge-outline mono", text: showHidden(ap.server)}),
                h("span", {class: "badge badge-outline", text: f.type === "passkey" ? "Passkey flow" : "Flow"})),
            f.changed ? h("div", {class: "alert alert-warning"}, icon("alert", 16), h("div", {class: "alert-body"},
                h("div", {class: "alert-title", text: "This flow changed since you always allowed it."}))) : null,
            list("Can call", f.calls.map(c => [
                h("span", {class: "mono", text: showHidden(c.method)}),
                c.passkeyFlow && f.type !== "passkey" ? h("span", {class: "muted text-sm", text: " in the passkey flow " + showHidden(c.passkeyFlow)}) : null,
                c.missing ? h("span", {class: "muted text-sm", text: " (not on this server)"}) : null,
                c.uses.map(u => h("div", {class: "text-sm ask-use"}, useText(u)))])),
            f.uploads.length ? list("Uploads a file to", f.uploads.map(u => [
                h("span", {class: "mono", text: u.method + " " + showHidden(u.url)}),
                u.uses.map(x => h("div", {class: "text-sm ask-use"}, useText(x)))])) : null,
            f.uploads.length ? h("p", {class: "muted text-sm", text: "You are asked again before a file goes to a server you haven't allowed."}) : null,
            f.uses.length ? list("Also", f.uses.map(useText)) : null,
            f.passes ? h("p", {class: "muted text-sm", text: "Later calls can send what earlier answers have in them. The definition shows where."}) : null,
            askVariables(f.variables),
            f.asks.length ? list("Asks the assistant for", f.asks.map(showHidden)) : null,
            h("p", {class: "muted text-sm", text: !f.saves.length ? "Saves no variables."
                : f.keeps ? "Saves " + names(f.saves) + " in the assistant's environment " + showHidden(ap.environment) + "."
                    : names(f.saves) + (f.saves.length === 1 ? " is" : " are") + " gone after the run. Your variables don't change."}),
            askDefinition("Definition", f.definition),
        ];
    }

    function askImportBody(ap) {
        const says = {added: "New", renamed: "New, under another name", replaced: "Replaces yours", skipped: "Already there"};
        return ap.import.map(x => h("div", {class: "ask-import"},
            h("div", {class: "ask-method", text: showHidden(x.storedName || x.name)}),
            h("div", {class: "ask-badges"},
                h("span", {class: "badge " + (x.status === "replaced" ? "badge-destructive" : "badge-secondary"), text: says[x.status] || x.status}),
                h("span", {class: "badge badge-outline", text: x.type === "saved" ? "Saved request" : x.type === "passkey" ? "Passkey flow" : "Flow"})),
            x.methods.length ? h("div", {class: "mono text-sm ask-use", text: x.methods.map(showHidden).join("\n")}) : null,
            askDefinition(x.before ? "New definition" : "Definition", x.definition),
            x.before ? askDefinition("Yours, which is lost", x.before) : null));
    }

    // A file that a flow of the assistant wants, and where one goes.
    function askFileBody(ap) {
        const f = ap.file || ap.upload;
        const badges = h("div", {class: "ask-badges"},
            h("span", {class: "badge " + (ap.environment ? "badge-secondary" : "badge-outline"), text: envLabel(ap.environment)}),
            h("span", {class: "badge badge-outline", text: "Flow " + showHidden(f.flow)}));
        const file = f.path ? [h("div", {class: "md-title", text: "File"}),
            h("div", {class: "mono ask-path", text: showHidden(f.path)}), h("div", {class: "muted text-sm", text: fileSize(f.size)})] : null;
        if (ap.kind === "upload") {
            return [h("div", {class: "ask-method mono", text: showHidden(f.origin)}), badges, file,
                h("div", {class: "md-title", text: "Sent to"}),
                h("div", {class: "mono ask-path", text: f.method + " " + showHidden(f.target)}),
                f.headers.length ? h("div", {class: "muted text-sm", text: "With the headers " + f.headers.map(showHidden).join(", ")}) : null];
        }
        return [badges, file || h("p", {text: "It asks you to choose a file for this flow."}),
            f.addresses.length ? [h("div", {class: "md-title", text: "The flow uploads it to"}), h("ul", {class: "ask-list"}, f.addresses.map(a => h("li", {class: "mono", text: showHidden(a)})))] : null,
            h("p", {class: "muted text-sm", text: "You are asked again before it goes to a server you haven't allowed."})];
    }

    function buildAsk(ap) {
        const isCall = ap.kind === "call";
        const isFile = ap.kind === "file" || ap.kind === "upload";
        const wants = askWants(ap);
        const envName = ap.environment ? showHidden(ap.environment) : "";
        const count = h("span", {class: "muted text-sm"});
        const left = h("span", {class: "muted text-sm ask-left"});
        const error = h("p", {class: "dialog-error", role: "alert"});
        error.hidden = true;
        const values = h("input", {type: "checkbox", class: "switch", checked: !!ap.showValues, "aria-label": "Let the assistant see the values"});
        const deny = h("button", {type: "button", class: "btn btn-outline btn-sm"}, "Deny");
        const always = h("button", {type: "button", class: "btn btn-outline btn-sm"}, envName ? "Always allow in " + envName : "Always allow with no environment");
        const once = h("button", {type: "button", class: "btn btn-primary btn-sm"}, ap.kind === "import" || ap.kind === "file" ? "Allow" : "Allow once");
        // a file of the user instead of the one the assistant wants
        const pick = h("input", {type: "file", class: "sr-only", tabindex: "-1", "aria-hidden": "true"});
        const other = h("button", {type: "button", class: "btn btn-sm " + (ap.file && !ap.file.path ? "btn-primary" : "btn-outline")}, icon("upload", 14),
            ap.file && !ap.file.path ? "Choose a file…" : "Choose another file…");
        other.addEventListener("click", () => pick.click());
        const uses = ap.newUses || [];
        const creds = ap.credentialFields || [];
        const headers = (ap.headers || []).map(m => {
            const from = m.from === "command line" ? "set on the command line" : m.from === "assistant" ? "from the assistant" : "from " + scopeName(m.from);
            return h("tr", null, h("th", {text: showHidden(m.name)}),
                h("td", null, m.hidden ? h("span", {class: "muted", text: "Hidden"}) : showHidden(m.value), h("span", {class: "muted text-sm", text: " " + from})));
        });
        const messages = ap.messages || [];
        const saves = (ap.saves || []).map(x => h("li", null, h("code", {class: "mono", text: "{{" + showHidden(x.variable) + "}}"}),
            " from " + (x.from === "response" ? (x.path ? "the field " : "the whole answer") : "the " + x.from + " "), h("span", {class: "mono", text: showHidden(x.path)})));
        const callBody = () => [

                h("div", {class: "ask-method mono", text: ap.service + "/" + ap.method}),
                h("div", {class: "ask-badges"},
                    h("span", {class: "badge " + (envName ? "badge-secondary" : "badge-outline"), text: envLabel(ap.environment)}),
                    h("span", {class: "badge badge-outline mono", text: showHidden(ap.server)}),
                    ap.streaming !== "none" ? h("span", {class: "badge badge-stream", text: "stream"}) : null),
                uses.length ? h("div", {class: "alert alert-warning"}, icon("alert", 16), h("div", {class: "alert-body"},
                    ap.known ? h("div", {class: "alert-title", text: "You allowed this method, but not this:"}) : null,
                    uses.map(u => h("div", {class: "alert-desc"}, useText(u))))) : null,
                messages.length ? messages.map((m, i) => [
                    messages.length > 1 ? h("div", {class: "md-title", text: "Message " + (i + 1) + " of " + messages.length}) : null,
                    codeBlock(showHidden(m)),
                ]) : h("p", {class: "muted text-sm", text: "An empty request."}),
                headers.length ? h("details", {class: "ask-headers"},
                    h("summary", null, icon("chevron-down", 14, "chevron"), plural(headers.length, "header")),
                    h("div", {class: "kv-wrap"}, h("table", {class: "kv-table"}, headers))) : null,
                saves.length ? [h("div", {class: "md-title", text: "Saves in " + envName}), h("ul", {class: "ask-list text-sm"}, saves)] : null,
                askVariables(ap.variables),
        ];
        const el = h("section", {class: "ask", "aria-label": "An assistant wants to " + wants.what},
            h("div", {class: "ask-head"}, icon("bot", 16),
                h("span", {class: "ask-title"}, (ap.client ? "“" + showHidden(ap.client) + "”" : "An assistant") + " wants to " + (isCall ? "call" : wants.what)),
                count, h("div", {class: "gu-spacer"}), left),
            h("div", {class: "ask-body"}, isCall ? callBody() : ap.kind === "flow" ? askFlowBody(ap) : isFile ? askFileBody(ap) : askImportBody(ap)),
            ap.kind === "file" ? h("div", {class: "ask-foot"}, error, h("div", {class: "ask-actions"}, deny, h("div", {class: "gu-spacer"}), pick, other, ap.file.path ? once : null))
            : ap.kind === "upload" ? h("div", {class: "ask-foot"}, error, h("div", {class: "ask-actions"}, deny, h("div", {class: "gu-spacer"}), always, once),
                h("p", {class: "dlg-hint", text: "Always covers all uploads to this server " + (envName ? "in " + envName : "with no environment") + ", from any flow."}))
            : ap.kind === "import" ? h("div", {class: "ask-foot"}, error, h("div", {class: "ask-actions"}, deny, h("div", {class: "gu-spacer"}), once))
            : h("div", {class: "ask-foot"},
                h("label", {class: "dlg-switch"}, values, h("span", null,
                    h("span", {class: "dlg-label", text: "Let the assistant see the values"}),
                    h("span", {class: "dlg-hint", text: isCall ? "In this answer. Off: it sees only the status and field names." : "In the answers of this run. Off: it sees only how each step ended."}),
                    creds.length ? h("span", {class: "dlg-hint ask-credentials", title: creds.join(", "), text: "The answer may contain credentials: " +
                        creds.slice(0, 3).join(", ") + (creds.length > 3 ? " and " + (creds.length - 3) + " more" : "") + "."}) : null)),
                error,
                h("div", {class: "ask-actions"}, deny, h("div", {class: "gu-spacer"}), always, once),
                h("p", {class: "dlg-hint", text: !isCall ? "Allowing covers the whole run. Always covers later runs on this server " + (envName ? "in " + envName : "with no environment") +
                    " too, until the flow or one of its passkey flows changes." : "Always covers any request to this method on this server " + (envName ? "in " + envName : "with no environment") +
                    ". The switch then also covers your own requests to it in history."})));
        if (el.showPopover) {
            el.setAttribute("popover", "manual");
        }
        const card = {el: el, id: ap.id, count: count, left: left, expires: Date.parse(ap.expiresAt), shownAt: performance.now(), busy: false};
        const buttons = [deny, always, once, other];
        const answer = async (decision, file) => {
            if (card.busy || ask !== card || performance.now() - card.shownAt < ASK_DELAY_MS) {
                return;
            }
            card.busy = true;
            error.hidden = true;
            buttons.forEach(b => {
                b.disabled = true;
            });
            answered.add(ap.id);
            try {
                const url = assistantURI + "/approvals/" + encodeURIComponent(ap.id);
                if (file) {
                    await giveFile(url + "/file", file);
                } else {
                    await api(url, {method: "POST", body: {decision: decision, showValues: values.checked}});
                }
                settled.add(ap.id);
                dropWaiting(ap.id);
            } catch (e) {
                answered.delete(ap.id);
                if (e.status !== 410) {
                    error.textContent = e.message;
                    error.hidden = false;
                }
            }
            await refreshAssistant();
            card.busy = false;
            buttons.forEach(b => {
                b.disabled = false;
            });
        };
        pick.addEventListener("change", () => {
            if (pick.files && pick.files[0]) {
                answer("once", pick.files[0]);
            }
            pick.value = "";
        });
        deny.addEventListener("click", () => answer("deny"));
        always.addEventListener("click", () => answer("always"));
        once.addEventListener("click", () => answer("once"));
        return card;
    }

    async function giveFile(url, file) {
        let resp;
        try {
            resp = await fetch(url, {method: "POST", body: file, credentials: "same-origin",
                headers: Object.assign(requestHeaders(url, "POST", false), {"X-File-Name": encodeURIComponent(file.name)})});
        } catch (e) {
            throw new Error("Couldn't send the file to grpcui.");
        }
        if (!resp.ok) {
            const err = new Error((await resp.text()).trim() || "HTTP " + resp.status);
            err.status = resp.status;
            throw err;
        }
    }

    const askStatus = h("div", {class: "sr-only", role: "status", "aria-live": "polite"});

    function renderAsk() {
        const waiting = assistant.approvals;
        if (ask && !waiting.some(ap => ap.id === ask.id)) {
            clearInterval(ask.tick);
            ask.el.remove();
            if (!answered.has(ask.id)) {
                toast("The assistant's request is no longer waiting");
            }
            ask = null;
        }
        ROOT.classList.toggle("gu-asking", waiting.length > 0);
        if (waiting.length === 0) {
            askStatus.textContent = "";
            return;
        }
        if (!ask) {
            const card = ask = buildAsk(waiting[0]);
            const tick = () => {
                const s = Math.max(0, Math.ceil((card.expires - Date.now()) / 1000));
                card.left.textContent = Math.floor(s / 60) + ":" + String(s % 60).padStart(2, "0") + " left";
            };
            tick();
            card.tick = setInterval(tick, 1000);
            // empty in between, so that the same text is announced again
            askStatus.textContent = "";
            setTimeout(() => {
                if (ask === card) {
                    askStatus.textContent = "An assistant wants to " + askWants(waiting[0]).what + ": " + askWants(waiting[0]).name + ". Answer in the card at the end of the page.";
                }
            }, 100);
        }
        const at = waiting.findIndex(ap => ap.id === ask.id);
        ask.count.textContent = waiting.length > 1 ? (at + 1) + " of " + waiting.length : "";
        placeAsk();
    }

    // An open modal dialog makes everything outside it unusable, so the card
    // moves into it and back.
    function placeAsk() {
        if (!ask) {
            return;
        }
        const host = overlayHost();
        if (ask.el.parentNode === host) {
            return;
        }
        host.append(askStatus, ask.el);
        if (ask.el.showPopover) {
            try {
                ask.el.showPopover();
            } catch (e) {
                // it still shows, below other things in the worst case
            }
        }
    }

    function openAssistantSheet() {
        const url = new URL("mcp", window.location.href.replace(/[?#].*$/, "")).toString();
        const command = "claude mcp add --transport http grpcui " + shellQuote(url);
        const copyRow = (label, text) => {
            const copy = h("button", {type: "button", class: "btn btn-outline btn-xs"}, icon("copy", 13), "Copy");
            copy.addEventListener("click", async () => {
                toast(await copyText(text) ? "Copied" : "Couldn't copy", {variant: "success"});
            });
            return h("div", {class: "as-copy"}, h("div", {class: "dlg-label", text: label}), h("div", {class: "as-copy-row"}, h("code", {class: "code", text: text}), copy));
        };
        const clients = h("p", {class: "muted text-sm"});
        const pause = h("input", {type: "checkbox", class: "switch"});
        const notify = h("input", {type: "checkbox", class: "switch"});
        const perms = h("div");
        const allowAll = h("div", {class: "alert alert-warning", hidden: true}, icon("alert", 16), h("div", {class: "alert-body"},
            h("div", {class: "alert-title", text: "All calls are allowed"}),
            h("div", {class: "alert-desc", text: "grpcui was started with -mcp-allow-all. The assistant calls methods without asking you, and sees the values in the answers. Pause it to stop that."})));
        const permsUnused = h("p", {class: "muted text-sm", hidden: true, text: "These don't matter for new calls now, because all are allowed. The values switch still covers your own calls in history."});
        const setting = (input, label, hint) => h("label", {class: "dlg-switch"}, input,
            h("span", null, h("span", {class: "dlg-label", text: label}), h("span", {class: "dlg-hint", text: hint})));

        pause.addEventListener("change", async () => {
            try {
                await api(assistantURI + "/pause", {method: "POST", body: {paused: pause.checked}});
            } catch (e) {
                toast("Couldn't " + (pause.checked ? "pause" : "resume") + " the assistant", {variant: "error", description: e.message});
            }
            refreshAssistant();
        });
        notify.checked = storage.get(NOTIFY_KEY) === "1" && !!window.Notification && Notification.permission === "granted";
        notify.disabled = !window.Notification;
        notify.addEventListener("change", async () => {
            if (notify.checked && await Notification.requestPermission() !== "granted") {
                notify.checked = false;
                toast("Your browser doesn't allow notifications for this page", {variant: "error"});
            }
            storage.set(NOTIFY_KEY, notify.checked ? "1" : "0");
        });

        let shownPerms = null;
        const changePerm = async (p, opts) => {
            try {
                await api(assistantURI + "/permissions/" + p.id, opts);
            } catch (e) {
                shownPerms = null; // the switch shows what was wanted
                if (e.status !== 404) {
                    toast("Couldn't change that permission", {variant: "error", description: e.message});
                }
            }
            refreshAssistant();
        };
        const permRow = p => {
            const isFlow = p.service.startsWith("flow:");
            const isUpload = p.service === "upload:";
            // a flow's uses are its hash and what is in the definition
            const uses = isFlow ? [] : p.uses || [];
            const values = h("input", {type: "checkbox", class: "switch", checked: p.showValues, "aria-label": "Let the assistant see the values of " + p.method});
            const remove = h("button", {type: "button", class: "btn btn-ghost btn-icon btn-xs", "aria-label": "Remove the permission for " + p.method, "data-tooltip": assistant.allowAll ? "Remove" : "Remove: ask again"}, icon("trash", 14));
            values.addEventListener("change", () => changePerm(p, {method: "PUT", body: {showValues: values.checked}}));
            remove.addEventListener("click", () => changePerm(p, {method: "DELETE"}));
            return h("div", {class: "as-perm"},
                h("div", {class: "as-perm-main"},
                    h("div", {class: "mono as-perm-method", text: isFlow || isUpload ? showHidden(p.method) : p.service + "/" + p.method}),
                    isUpload ? h("div", {class: "muted text-sm", text: "Uploads of files to this server"}) : null,
                    isFlow ? h("div", {class: "muted text-sm", text: (p.service === "flow:passkey" ? "Passkey flow" : "Flow") + ", until it changes"}) : null,
                    uses.map(u => h("div", {class: "muted text-sm"}, useText(u)))),
                isUpload ? null : h("label", {class: "as-perm-values text-sm", "data-tooltip": "Let the assistant see the values in answers, and in history"}, "Values", values),
                remove);
        };
        const render = () => {
            clients.textContent = assistant.clients.length ? "Connected: " + assistant.clients.map(showHidden).join(", ") : "Nothing is connected.";
            pause.checked = assistant.paused;
            sheet.setDescription(about + (assistant.allowAll ? "" : " You are asked before it calls one or runs a flow."));
            allowAll.hidden = !assistant.allowAll;
            notifySetting.hidden = !!assistant.allowAll; // none will wait
            permsUnused.hidden = !assistant.allowAll || assistant.permissions.length === 0;
            const now = JSON.stringify([!!assistant.allowAll, assistant.permissions]);
            if (now === shownPerms) {
                return;
            }
            shownPerms = now;
            const groups = new Map();
            assistant.permissions.forEach(p => groups.set(p.environmentId, (groups.get(p.environmentId) || []).concat([p])));
            perms.replaceChildren(...(groups.size === 0
                ? [h("p", {class: "muted text-sm", text: assistant.allowAll ? "None." : "None. Choose Always allow when the assistant asks, and the method shows up here."})]
                : Array.from(groups.values()).map(list => h("div", {class: "as-group"},
                    h("div", {class: "md-title", text: envLabel(list[0].environment)}), list.map(permRow)))));
        };
        const notifySetting = setting(notify, "Notify me on this computer when it waits for me", "While this page is hidden.");
        const about = "Lets an AI assistant call methods and run flows through grpcui, over MCP.";
        const sheet = openSheet({
            title: "Assistant",
            description: about,
            body: h("div", {class: "as-body"},
                allowAll,
                h("section", null, h("h3", {class: "as-title", text: "Connect"}),
                    copyRow("Address", url), copyRow("Claude Code", command),
                    h("p", {class: "muted text-sm", text: "If grpcui was started with -mcp-token-file, clients also need the header “Authorization: Bearer” with that token."}),
                    clients),
                h("section", null, h("h3", {class: "as-title", text: "Control"}),
                    setting(pause, "Pause the assistant", "Denies waiting calls and stops running ones. Off again after a restart."),
                    notifySetting),
                h("section", null, h("h3", {class: "as-title", text: "Always allowed"}), permsUnused, perms)),
            onClose: () => {
                assistantView = null;
            },
        });
        assistantView = {render: render};
        if (assistant) {
            render();
        }
        refreshAssistant();
    }

    // What an assistant's call returned, in its history entry.
    function assistantAnswer(item) {
        const box = h("div", {class: "hist-answer"}, h("div", {class: "md-title", text: "Returned to the assistant"}), h("p", {class: "muted text-sm", text: "Loading…"}));
        const url = assistantURI + "/calls/" + encodeURIComponent(item.id);
        const say = text => box.lastChild.replaceWith(h("p", {class: "muted text-sm", text: text}));
        api(url).then(res => {
            const r = res.result;
            const shared = h("input", {type: "checkbox", class: "switch", checked: res.shared});
            shared.addEventListener("change", async () => {
                try {
                    await api(url, {method: "PUT", body: {shared: shared.checked}});
                } catch (e) {
                    shared.checked = !shared.checked;
                    toast("Couldn't change that", {variant: "error", description: e.message});
                }
            });
            const parts = [h("label", {class: "dlg-switch"}, shared, h("span", null,
                h("span", {class: "dlg-label", text: "Let the assistant see the values"}),
                h("span", {class: "dlg-hint", text: "In this answer, when it reads its history. What it already saw can't be taken back."})))];
            if (r.cut_off) {
                parts.push(h("p", {class: "muted text-sm", text: r.cut_off.message}));
            }
            if (r.status.code !== 0) {
                parts.push(alertBox("destructive", r.status.name + " (code " + r.status.code + ")", showHidden(r.status.message || "")));
                (r.status.details || []).forEach(d => parts.push(codeBlock(showHidden(JSON.stringify(d, null, 2)))));
            }
            r.responses.forEach(m => parts.push(codeBlock(showHidden(JSON.stringify(m, null, 2)))));
            if (r.responses.length === 0 && r.status.code === 0) {
                parts.push(h("p", {class: "muted text-sm", text: "No response messages."}));
            }
            box.lastChild.replaceWith(...parts);
        }).catch(e => say(e.status === 404 ? "The answer isn't kept after grpcui restarts, or after 50 more calls." : e.message));
        return box;
    }

    // Listens for changes. Events only say what changed, so nothing is lost
    // when the connection is: everything is fetched again after connecting.
    async function followAssistant() {
        let wake = () => {};
        const wait = ms => new Promise(resolve => {
            wake = resolve;
            if (ms !== null) {
                setTimeout(resolve, ms);
            }
        });
        document.addEventListener("visibilitychange", () => {
            if (!document.hidden) {
                wake();
                if (assistantOnline) {
                    refreshAssistant();
                }
            }
        });
        let delay = 500;
        for (;;) {
            const started = performance.now();
            let replaced = false;
            const abort = new AbortController();
            let silence = 0;
            const heard = () => {
                clearTimeout(silence);
                silence = setTimeout(() => abort.abort(), 40000);
            };
            try {
                heard();
                const url = assistantURI + "/events";
                const resp = await fetch(url, {headers: requestHeaders(url, "GET", false), credentials: "same-origin", signal: abort.signal});
                if (!resp.ok) {
                    throw new Error("HTTP " + resp.status);
                }
                const reader = resp.body.getReader();
                const decoder = new TextDecoder();
                let buf = "";
                for (;;) {
                    const {value, done} = await reader.read();
                    if (done) {
                        break;
                    }
                    heard();
                    const lines = (buf + decoder.decode(value, {stream: true})).split("\n");
                    buf = lines.pop();
                    for (const line of lines) {
                        const type = JSON.parse(line).type;
                        if (type === "hello") {
                            assistantOnline = true;
                            delay = 500;
                        }
                        if (type === "hello" || type === "state") {
                            refreshAssistant();
                        }
                        if (type === "hello" || type === "history") {
                            refreshHistory();
                        }
                        if (type === "hello" || type === "settings") {
                            refreshSettings();
                        }
                        if (type === "library") {
                            reloadSaved();
                            reloadRpcFlows();
                            reloadPasskeys().catch(() => {});
                        }
                        replaced = replaced || type === "replaced";
                    }
                }
            } catch (e) {
                if (debug) {
                    console.log("assistant events: " + e.message);
                }
            }
            clearTimeout(silence);
            assistantOnline = false;
            if (ask) {
                refreshAssistant(); // or it would stay when grpcui is gone
            }
            if (replaced) {
                // Browsers limit how many connections all tabs together can
                // have, so hidden tabs give theirs up to newer ones.
                if (document.hidden) {
                    await wait(null);
                } else {
                    await wait(Math.max(0, 2000 - (performance.now() - started)));
                }
                continue;
            }
            await wait(delay);
            delay = Math.min(delay * 2, 5000);
        }
    }

    if (assistantURI) {
        const btn = qs("#gu-assistant-btn");
        btn.hidden = false;
        btn.addEventListener("click", openAssistantSheet);
        ROOT.appendChild(askStatus);
        new MutationObserver(placeAsk).observe(ROOT, {childList: true, subtree: true, attributes: true, attributeFilter: ["open"]});
        followAssistant();
    }

    // ---------------------------------------------------------------------
    // Server status: the dot in the target badge shows whether the gRPC
    // server is up, and the schema is refreshed when the server reports a
    // new one (such as when the server comes up after the web UI started).
    // ---------------------------------------------------------------------

    const STATUS_POLL_UP_MS = 5000;
    const STATUS_POLL_DOWN_MS = 2000;
    let serverState = "unknown";
    let schemaVersion = cfg.schemaVersion || 0;
    let statusTimer = null;
    let statusChecking = false;

    function renderServerState(st) {
        const badge = qs(".gu-target", rootEl);
        if (!badge) {
            return;
        }
        const dot = qs(".gu-dot", badge);
        if (dot) {
            dot.classList.toggle("gu-dot-down", st.state === "down");
            dot.classList.toggle("gu-dot-unknown", st.state !== "up" && st.state !== "down");
        }
        let tip = "Connected to " + target;
        if (st.state === "down") {
            tip = "Can't reach " + target + (st.error ? ": " + st.error : "") + ". Waiting for it to come up.";
        } else if (st.state !== "up") {
            tip = "Checking " + target + "…";
        }
        badge.setAttribute("data-tooltip", tip);
    }

    async function checkServerStatus() {
        statusTimer = null;
        if (statusChecking) {
            return;
        }
        statusChecking = true;
        try {
            await updateServerStatus();
        } finally {
            statusChecking = false;
        }
        scheduleStatusCheck();
    }

    async function updateServerStatus() {
        let st;
        try {
            st = await api(cfg.statusURI);
        } catch (e) {
            // the gRPC UI server itself is unreachable
            st = {state: "unknown", schemaVersion: schemaVersion};
        }
        const prev = serverState;
        serverState = st.state;
        renderServerState(st);
        if (prev === "up" && st.state === "down") {
            toast("The gRPC server is down", {variant: "error", description: (st.error ? st.error + "\n" : "") + "Waiting for it to come up."});
        }
        if (st.schemaVersion && st.schemaVersion !== schemaVersion) {
            const wanted = st.schemaVersion;
            try {
                await reloadSchema(true);
                schemaVersion = wanted;
            } catch (e) {
                // try again at the next check
            }
        }
        if (prev === "down" && st.state === "up") {
            toast("The gRPC server is up");
        }
        if (prev !== st.state && !serviceNames.length && !state.service) {
            // these say whether it's waiting for the server
            renderTree();
            showNoMethods();
        }
    }

    function scheduleStatusCheck() {
        if (statusTimer !== null || statusChecking || document.hidden) {
            return;
        }
        statusTimer = setTimeout(checkServerStatus, serverState === "up" ? STATUS_POLL_UP_MS : STATUS_POLL_DOWN_MS);
    }

    if (cfg.statusURI) {
        renderServerState({state: "unknown"});
        document.addEventListener("visibilitychange", () => {
            if (document.hidden) {
                if (statusTimer !== null) {
                    clearTimeout(statusTimer);
                    statusTimer = null;
                }
            } else if (statusTimer === null) {
                checkServerStatus();
            }
        });
        checkServerStatus();
    }

    if (cfg.reloadURI) {
        els.reload.hidden = false;
        els.reload.addEventListener("click", () => reloadSchema().catch(() => {}));
    }

    renderTree();
    resetResponse();
    const first = initialSelection();
    if (first) {
        selectMethod(first.service, first.method);
    } else {
        showNoMethods();
    }
};

})();
