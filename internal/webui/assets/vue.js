// node_modules/@vue/shared/dist/shared.esm-bundler.js
// @__NO_SIDE_EFFECTS__
function e(e) {
	let t = /* @__PURE__ */ Object.create(null);
	for (let n of e.split(",")) t[n] = 1;
	return (e) => e in t;
}
var t = {}, n = [], r = () => {}, i = () => !1, a = (e) => e.charCodeAt(0) === 111 && e.charCodeAt(1) === 110 && (e.charCodeAt(2) > 122 || e.charCodeAt(2) < 97), o = (e) => e.startsWith("onUpdate:"), s = Object.assign, c = (e, t) => {
	let n = e.indexOf(t);
	n > -1 && e.splice(n, 1);
}, l = Object.prototype.hasOwnProperty, u = (e, t) => l.call(e, t), d = Array.isArray, f = (e) => x(e) === "[object Map]", p = (e) => x(e) === "[object Set]", m = (e) => x(e) === "[object Date]", h = (e) => typeof e == "function", g = (e) => typeof e == "string", _ = (e) => typeof e == "symbol", v = (e) => typeof e == "object" && !!e, y = (e) => (v(e) || h(e)) && h(e.then) && h(e.catch), b = Object.prototype.toString, x = (e) => b.call(e), S = (e) => x(e).slice(8, -1), C = (e) => x(e) === "[object Object]", w = (e) => g(e) && e !== "NaN" && e[0] !== "-" && "" + parseInt(e, 10) === e, T = /* @__PURE__ */ e(",key,ref,ref_for,ref_key,onVnodeBeforeMount,onVnodeMounted,onVnodeBeforeUpdate,onVnodeUpdated,onVnodeBeforeUnmount,onVnodeUnmounted"), E = (e) => {
	let t = /* @__PURE__ */ Object.create(null);
	return ((n) => t[n] || (t[n] = e(n)));
}, ee = /-\w/g, D = E((e) => e.replace(ee, (e) => e.slice(1).toUpperCase())), O = /\B([A-Z])/g, k = E((e) => e.replace(O, "-$1").toLowerCase()), te = E((e) => e.charAt(0).toUpperCase() + e.slice(1)), A = E((e) => e ? `on${te(e)}` : ""), j = (e, t) => !Object.is(e, t), ne = (e, ...t) => {
	for (let n = 0; n < e.length; n++) e[n](...t);
}, M = (e, t, n, r = !1) => {
	Object.defineProperty(e, t, {
		configurable: !0,
		enumerable: !1,
		writable: r,
		value: n
	});
}, re = (e) => {
	let t = parseFloat(e);
	return isNaN(t) ? e : t;
}, N, ie = () => N ||= typeof globalThis < "u" ? globalThis : typeof self < "u" ? self : typeof window < "u" ? window : typeof global < "u" ? global : {};
function ae(e) {
	if (d(e)) {
		let t = {};
		for (let n = 0; n < e.length; n++) {
			let r = e[n], i = g(r) ? P(r) : ae(r);
			if (i) for (let e in i) t[e] = i[e];
		}
		return t;
	}
	if (g(e) || v(e)) return e;
}
var oe = /;(?![^(]*\))/g, se = /:([^]+)/, ce = /"(?:[^"\\]|\\[^])*"|'(?:[^'\\]|\\[^])*'|\\[^]|\/\*[^]*?\*\//g;
function P(e) {
	let t = {};
	return e.replace(ce, (e) => e.startsWith("/*") ? "" : e).split(oe).forEach((e) => {
		if (e) {
			let n = e.split(se);
			n.length > 1 && (t[n[0].trim()] = n[1].trim());
		}
	}), t;
}
function le(e) {
	let t = "";
	if (g(e)) t = e;
	else if (d(e)) for (let n = 0; n < e.length; n++) {
		let r = le(e[n]);
		r && (t += r + " ");
	}
	else if (v(e)) for (let n in e) e[n] && (t += n + " ");
	return t.trim();
}
var ue = /* @__PURE__ */ e("itemscope,allowfullscreen,formnovalidate,ismap,nomodule,novalidate,readonly");
function de(e) {
	return !!e || e === "";
}
function F(e, t, n) {
	if (e.length !== t.length) return !1;
	let r = !0;
	for (let i = 0; r && i < e.length; i++) r = L(e[i], t[i], n);
	return r;
}
function I(e, t, n) {
	if (e.size !== t.size) return !1;
	let r = Array.from(t), i = new Uint8Array(r.length);
	for (let t of e) {
		let e = -1;
		for (let a = 0; a < r.length; a++) if (!i[a] && L(t, r[a], n)) {
			e = a;
			break;
		}
		if (e < 0) return !1;
		i[e] = 1;
	}
	return !0;
}
function fe(e, t, n) {
	let r = f(e), i = f(t);
	if (r || i || (r = p(e), i = p(t), r || i)) return r && i ? I(e, t, n) : !1;
	if (Object.keys(e).length !== Object.keys(t).length) return !1;
	for (let r in e) {
		let i = e.hasOwnProperty(r), a = t.hasOwnProperty(r);
		if (i && !a || !i && a || !L(e[r], t[r], n)) return !1;
	}
	return String(e) === String(t);
}
function pe(e, t, n, r) {
	n ||= [/* @__PURE__ */ new Map(), /* @__PURE__ */ new Map()];
	let [i, a] = n;
	if (i.has(e) || a.has(t)) return i.get(e) === t && a.get(t) === e;
	i.set(e, t), a.set(t, e);
	let o = r(e, t, n);
	return i.delete(e), a.delete(t), o;
}
function L(e, t, n) {
	if (e === t) return !0;
	let r = m(e), i = m(t);
	return r || i ? r && i ? e.getTime() === t.getTime() : !1 : (r = _(e), i = _(t), r || i ? e === t : (r = d(e), i = d(t), r || i ? r && i ? pe(e, t, n, F) : !1 : (r = v(e), i = v(t), r || i ? !r || !i ? !1 : pe(e, t, n, fe) : String(e) === String(t))));
}
function R(e, t) {
	return e.findIndex((e) => L(e, t));
}
var me = (e) => !!(e && e.__v_isRef === !0), z = (e) => g(e) ? e : e == null ? "" : d(e) || v(e) && (e.toString === b || !h(e.toString)) ? me(e) ? z(e.value) : JSON.stringify(e, he, 2) : String(e), he = (e, t) => me(t) ? he(e, t.value) : f(t) ? { [`Map(${t.size})`]: [...t.entries()].reduce((e, [t, n], r) => (e[ge(t, r) + " =>"] = n, e), {}) } : p(t) ? { [`Set(${t.size})`]: [...t.values()].map((e) => ge(e)) } : _(t) ? ge(t) : v(t) && !d(t) && !C(t) ? String(t) : t, ge = (e, t = "") => _(e) ? `Symbol(${e.description ?? t})` : e, B, _e = class {
	constructor(e = !1) {
		this.detached = e, this._active = !0, this._on = 0, this.effects = [], this.cleanups = [], this._isPaused = !1, this._warnOnRun = !0, this.__v_skip = !0, !e && B && (B.active ? (this.parent = B, this.index = (B.scopes || (B.scopes = [])).push(this) - 1) : (this._active = !1, this._warnOnRun = !1));
	}
	get active() {
		return this._active;
	}
	pause() {
		if (this._active) {
			this._isPaused = !0;
			let e, t;
			if (this.scopes) {
				let n = this.scopes.slice();
				for (e = 0, t = n.length; e < t; e++) n[e].pause();
			}
			for (e = 0, t = this.effects.length; e < t; e++) this.effects[e].pause();
		}
	}
	resume() {
		if (this._active && this._isPaused) {
			this._isPaused = !1;
			let e, t;
			if (this.scopes) {
				let n = this.scopes.slice();
				for (e = 0, t = n.length; e < t; e++) n[e].resume();
			}
			let n = this.effects.slice();
			for (e = 0, t = n.length; e < t; e++) n[e].resume();
		}
	}
	run(e) {
		if (this._active) {
			let t = B;
			try {
				return B = this, e();
			} finally {
				B = t;
			}
		}
	}
	on() {
		++this._on === 1 && (this.prevScope = B, B = this);
	}
	off() {
		if (this._on > 0 && --this._on === 0) {
			if (B === this) B = this.prevScope;
			else {
				let e = B;
				for (; e;) {
					if (e.prevScope === this) {
						e.prevScope = this.prevScope;
						break;
					}
					e = e.prevScope;
				}
			}
			this.prevScope = void 0;
		}
	}
	stop(e) {
		if (this._active) {
			this._active = !1;
			let t, n;
			for (t = 0, n = this.effects.length; t < n; t++) this.effects[t].stop();
			for (this.effects.length = 0, t = 0, n = this.cleanups.length; t < n; t++) this.cleanups[t]();
			if (this.cleanups.length = 0, this.scopes) {
				let e = this.scopes.slice();
				for (t = 0, n = e.length; t < n; t++) e[t].stop(!0);
				this.scopes.length = 0;
			}
			if (!this.detached && this.parent && !e) {
				let e = this.parent.scopes.pop();
				e && e !== this && (this.parent.scopes[this.index] = e, e.index = this.index);
			}
			this.parent = void 0;
		}
	}
};
function ve() {
	return B;
}
var V, ye = /* @__PURE__ */ new WeakSet(), be = class {
	constructor(e) {
		this.fn = e, this.deps = void 0, this.depsTail = void 0, this.flags = 5, this.next = void 0, this.cleanup = void 0, this.scheduler = void 0, B && (B.active ? B.effects.push(this) : this.flags &= -2);
	}
	pause() {
		this.flags |= 64;
	}
	resume() {
		this.flags & 64 && (this.flags &= -65, ye.has(this) && (ye.delete(this), this.trigger()));
	}
	notify() {
		this.flags & 2 && !(this.flags & 32) || this.flags & 8 || we(this);
	}
	run() {
		if (!(this.flags & 1)) return this.fn();
		this.flags |= 2, W(this), De(this);
		let e = V, t = je;
		V = this, je = !0;
		try {
			return this.fn();
		} finally {
			H(this), V = e, je = t, this.flags &= -3;
		}
	}
	stop() {
		if (this.flags & 1) {
			for (let e = this.deps; e; e = e.nextDep) U(e);
			this.deps = this.depsTail = void 0, W(this), this.onStop && this.onStop(), this.flags &= -2;
		}
	}
	trigger() {
		this.flags & 64 ? ye.add(this) : this.scheduler ? this.scheduler() : this.runIfDirty();
	}
	runIfDirty() {
		Oe(this) && this.run();
	}
	get dirty() {
		return Oe(this);
	}
}, xe = 0, Se, Ce;
function we(e, t = !1) {
	e.flags |= 8, t ? (e.next = Ce, Ce = e) : (e.next = Se, Se = e);
}
function Te() {
	xe++;
}
function Ee() {
	if (--xe > 0) return;
	if (Ce) {
		let e = Ce;
		for (Ce = void 0; e;) {
			let t = e.next;
			e.next = void 0, e.flags &= -9, e = t;
		}
	}
	let e;
	for (; Se;) {
		let t = Se;
		for (Se = void 0; t;) {
			let n = t.next;
			if (t.next = void 0, t.flags &= -9, t.flags & 1) try {
				t.trigger();
			} catch (t) {
				e ||= t;
			}
			t = n;
		}
	}
	if (e) throw e;
}
function De(e) {
	for (let t = e.deps; t; t = t.nextDep) t.version = -1, t.prevActiveLink = t.dep.activeLink, t.dep.activeLink = t;
}
function H(e) {
	let t, n = e.depsTail, r = n;
	for (; r;) {
		let e = r.prevDep;
		r.version === -1 ? (r === n && (n = e), U(r), Ae(r)) : t = r, r.dep.activeLink = r.prevActiveLink, r.prevActiveLink = void 0, r = e;
	}
	e.deps = t, e.depsTail = n;
}
function Oe(e) {
	for (let t = e.deps; t; t = t.nextDep) if (t.dep.version !== t.version || t.dep.computed && (ke(t.dep.computed) || t.dep.version !== t.version)) return !0;
	return !!e._dirty;
}
function ke(e) {
	if (e.flags & 4 && !(e.flags & 16) || (e.flags &= -17, e.globalVersion === Fe) || (e.globalVersion = Fe, !e.isSSR && e.flags & 128 && (!e.deps && !e._dirty || !Oe(e)))) return;
	e.flags |= 2;
	let t = e.dep, n = V, r = je;
	V = e, je = !0;
	try {
		De(e);
		let n = e.fn(e._value);
		(t.version === 0 || j(n, e._value)) && (e.flags |= 128, e._value = n, t.version++);
	} catch (e) {
		throw t.version++, e;
	} finally {
		V = n, je = r, H(e), e.flags &= -3;
	}
}
function U(e, t = !1) {
	let { dep: n, prevSub: r, nextSub: i } = e;
	if (r && (r.nextSub = i, e.prevSub = void 0), i && (i.prevSub = r, e.nextSub = void 0), n.subs === e && (n.subs = r, !r && n.computed)) {
		n.computed.flags &= -5;
		for (let e = n.computed.deps; e; e = e.nextDep) U(e, !0);
	}
	!t && !--n.sc && n.map && n.map.delete(n.key);
}
function Ae(e) {
	let { prevDep: t, nextDep: n } = e;
	t && (t.nextDep = n, e.prevDep = void 0), n && (n.prevDep = t, e.nextDep = void 0);
}
var je = !0, Me = [];
function Ne() {
	Me.push(je), je = !1;
}
function Pe() {
	let e = Me.pop();
	je = e === void 0 || e;
}
function W(e) {
	let { cleanup: t } = e;
	if (e.cleanup = void 0, t) {
		let e = V;
		V = void 0;
		try {
			t();
		} finally {
			V = e;
		}
	}
}
var Fe = 0, Ie = class {
	constructor(e, t) {
		this.sub = e, this.dep = t, this.version = t.version, this.nextDep = this.prevDep = this.nextSub = this.prevSub = this.prevActiveLink = void 0;
	}
}, Le = class {
	constructor(e) {
		this.computed = e, this.version = 0, this.activeLink = void 0, this.subs = void 0, this.map = void 0, this.key = void 0, this.sc = 0, this.__v_skip = !0;
	}
	track(e) {
		if (!V || !je || V === this.computed) return;
		let t = this.activeLink;
		if (t === void 0 || t.sub !== V) t = this.activeLink = new Ie(V, this), V.deps ? (t.prevDep = V.depsTail, V.depsTail.nextDep = t, V.depsTail = t) : V.deps = V.depsTail = t, Re(t);
		else if (t.version === -1 && (t.version = this.version, t.nextDep)) {
			let e = t.nextDep;
			e.prevDep = t.prevDep, t.prevDep && (t.prevDep.nextDep = e), t.prevDep = V.depsTail, t.nextDep = void 0, V.depsTail.nextDep = t, V.depsTail = t, V.deps === t && (V.deps = e);
		}
		return t;
	}
	trigger(e) {
		this.version++, Fe++, this.notify(e);
	}
	notify(e) {
		Te();
		try {
			for (let e = this.subs; e; e = e.prevSub) e.sub.notify() && e.sub.dep.notify();
		} finally {
			Ee();
		}
	}
};
function Re(e) {
	if (e.dep.sc++, e.sub.flags & 4) {
		let t = e.dep.computed;
		if (t && !e.dep.subs) {
			t.flags |= 20;
			for (let e = t.deps; e; e = e.nextDep) Re(e);
		}
		let n = e.dep.subs;
		n !== e && (e.prevSub = n, n && (n.nextSub = e)), e.dep.subs = e;
	}
}
var ze = /* @__PURE__ */ new WeakMap(), Be = /* @__PURE__ */ Symbol(""), Ve = /* @__PURE__ */ Symbol(""), He = /* @__PURE__ */ Symbol("");
function Ue(e, t, n) {
	if (je && V) {
		let t = ze.get(e);
		t || ze.set(e, t = /* @__PURE__ */ new Map());
		let r = t.get(n);
		r || (t.set(n, r = new Le()), r.map = t, r.key = n), r.track();
	}
}
function We(e, t, n, r, i, a) {
	let o = ze.get(e);
	if (!o) {
		Fe++;
		return;
	}
	let s = (e) => {
		e && e.trigger();
	};
	if (Te(), t === "clear") o.forEach(s);
	else {
		let i = d(e), a = i && w(n);
		if (i && n === "length") {
			let e = Number(r);
			o.forEach((t, n) => {
				(n === "length" || n === He || !_(n) && n >= e) && s(t);
			});
		} else switch ((n !== void 0 || o.has(void 0)) && s(o.get(n)), a && s(o.get(He)), t) {
			case "add":
				i ? a && s(o.get("length")) : (s(o.get(Be)), f(e) && s(o.get(Ve)));
				break;
			case "delete":
				i || (s(o.get(Be)), f(e) && s(o.get(Ve)));
				break;
			case "set": f(e) && s(o.get(Be));
		}
	}
	Ee();
}
function Ge(e) {
	let t = /* @__PURE__ */ Mt(e);
	return t === e || (Ue(t, "iterate", He), /* @__PURE__ */ At(e)) ? t : /* @__PURE__ */ kt(e) ? /* @__PURE__ */ Ot(e) ? t.map((e) => Ft(Pt(e))) : t.map(Ft) : t.map(Pt);
}
function Ke(e) {
	return Ue(e = /* @__PURE__ */ Mt(e), "iterate", He), e;
}
function qe(e, t) {
	return /* @__PURE__ */ kt(e) ? Ft(/* @__PURE__ */ Ot(e) ? Pt(t) : t) : Pt(t);
}
var Je = {
	__proto__: null,
	[Symbol.iterator]() {
		return Ye(this, Symbol.iterator, (e) => qe(this, e));
	},
	concat(...e) {
		return Ge(this).concat(...e.map((e) => d(e) ? Ge(e) : e));
	},
	entries() {
		return Ye(this, "entries", (e) => (e[1] = qe(this, e[1]), e));
	},
	every(e, t) {
		return Ze(this, "every", e, t, void 0, arguments);
	},
	filter(e, t) {
		return Ze(this, "filter", e, t, (e) => e.map((e) => qe(this, e)), arguments);
	},
	find(e, t) {
		return Ze(this, "find", e, t, (e) => qe(this, e), arguments);
	},
	findIndex(e, t) {
		return Ze(this, "findIndex", e, t, void 0, arguments);
	},
	findLast(e, t) {
		return Ze(this, "findLast", e, t, (e) => qe(this, e), arguments);
	},
	findLastIndex(e, t) {
		return Ze(this, "findLastIndex", e, t, void 0, arguments);
	},
	forEach(e, t) {
		return Ze(this, "forEach", e, t, void 0, arguments);
	},
	includes(...e) {
		return $e(this, "includes", e);
	},
	indexOf(...e) {
		return $e(this, "indexOf", e);
	},
	join(e) {
		return Ge(this).join(e);
	},
	lastIndexOf(...e) {
		return $e(this, "lastIndexOf", e);
	},
	map(e, t) {
		return Ze(this, "map", e, t, void 0, arguments);
	},
	pop() {
		return et(this, "pop");
	},
	push(...e) {
		return et(this, "push", e);
	},
	reduce(e, ...t) {
		return Qe(this, "reduce", e, t);
	},
	reduceRight(e, ...t) {
		return Qe(this, "reduceRight", e, t);
	},
	shift() {
		return et(this, "shift");
	},
	some(e, t) {
		return Ze(this, "some", e, t, void 0, arguments);
	},
	splice(...e) {
		return et(this, "splice", e);
	},
	toReversed() {
		return Ge(this).toReversed();
	},
	toSorted(e) {
		return Ge(this).toSorted(e);
	},
	toSpliced(...e) {
		return Ge(this).toSpliced(...e);
	},
	unshift(...e) {
		return et(this, "unshift", e);
	},
	values() {
		return Ye(this, "values", (e) => qe(this, e));
	}
};
function Ye(e, t, n) {
	let r = Ke(e), i = r[t]();
	return r !== e && !/* @__PURE__ */ At(e) && (i._next = i.next, i.next = () => {
		let e = i._next();
		return e.done || (e.value = n(e.value)), e;
	}), i;
}
var Xe = Array.prototype;
function Ze(e, t, n, r, i, a) {
	let o = Ke(e), s = o !== e && !/* @__PURE__ */ At(e), c = o[t];
	if (c !== Xe[t]) {
		let t = c.apply(e, a);
		return s ? Pt(t) : t;
	}
	let l = n;
	o !== e && (s ? l = function(t, r) {
		return n.call(this, qe(e, t), r, e);
	} : n.length > 2 && (l = function(t, r) {
		return n.call(this, t, r, e);
	}));
	let u = c.call(o, l, r);
	return s && i ? i(u) : u;
}
function Qe(e, t, n, r) {
	let i = Ke(e), a = i !== e && !/* @__PURE__ */ At(e), o = n, s = !1;
	i !== e && (a ? (s = r.length === 0, o = function(t, r, i) {
		return s && (s = !1, t = qe(e, t)), n.call(this, t, qe(e, r), i, e);
	}) : n.length > 3 && (o = function(t, r, i) {
		return n.call(this, t, r, i, e);
	}));
	let c = i[t](o, ...r);
	return s ? qe(e, c) : c;
}
function $e(e, t, n) {
	let r = /* @__PURE__ */ Mt(e);
	Ue(r, "iterate", He);
	let i = r[t](...n);
	return (i === -1 || i === !1) && /* @__PURE__ */ jt(n[0]) ? (n[0] = /* @__PURE__ */ Mt(n[0]), r[t](...n)) : i;
}
function et(e, t, n = []) {
	Ne(), Te();
	let r = (/* @__PURE__ */ Mt(e))[t].apply(e, n);
	return Ee(), Pe(), r;
}
var tt = /* @__PURE__ */ e("__proto__,__v_isRef,__isVue"), nt = new Set(/* @__PURE__ */ Object.getOwnPropertyNames(Symbol).filter((e) => e !== "arguments" && e !== "caller").map((e) => Symbol[e]).filter(_));
function rt(e) {
	_(e) || (e = String(e));
	let t = /* @__PURE__ */ Mt(this);
	return Ue(t, "has", e), t.hasOwnProperty(e);
}
var it = class {
	constructor(e = !1, t = !1) {
		this._isReadonly = e, this._isShallow = t;
	}
	get(e, t, n) {
		if (t === "__v_skip") return e.__v_skip;
		let r = this._isReadonly, i = this._isShallow;
		if (t === "__v_isReactive") return !r;
		if (t === "__v_isReadonly") return r;
		if (t === "__v_isShallow") return i;
		if (t === "__v_raw") return n === (r ? i ? St : xt : i ? bt : yt).get(e) || Object.getPrototypeOf(e) === Object.getPrototypeOf(n) ? e : void 0;
		let a = d(e);
		if (!r) {
			let e;
			if (a && (e = Je[t])) return e;
			if (t === "hasOwnProperty") return rt;
		}
		let o = Reflect.get(e, t, /* @__PURE__ */ It(e) ? e : n);
		if ((_(t) ? nt.has(t) : tt(t)) || (r || Ue(e, "get", t), i)) return o;
		if (/* @__PURE__ */ It(o)) {
			let e = a && w(t) ? o : o.value;
			return r && v(e) ? /* @__PURE__ */ Et(e) : e;
		}
		return v(o) ? r ? /* @__PURE__ */ Et(o) : /* @__PURE__ */ wt(o) : o;
	}
}, at = class extends it {
	constructor(e = !1) {
		super(!1, e);
	}
	set(e, t, n, r) {
		let i = e[t], a = d(e) && w(t);
		if (!this._isShallow) {
			let e = /* @__PURE__ */ kt(i);
			if (!/* @__PURE__ */ At(n) && !/* @__PURE__ */ kt(n) && (i = /* @__PURE__ */ Mt(i), n = /* @__PURE__ */ Mt(n)), !a && /* @__PURE__ */ It(i) && !/* @__PURE__ */ It(n)) return e || (i.value = n), !0;
		}
		let o = a ? Number(t) < e.length : u(e, t), s = Reflect.set(e, t, n, /* @__PURE__ */ It(e) ? e : r);
		return e === /* @__PURE__ */ Mt(r) && s && (o ? j(n, i) && We(e, "set", t, n, i) : We(e, "add", t, n)), s;
	}
	deleteProperty(e, t) {
		let n = u(e, t), r = e[t], i = Reflect.deleteProperty(e, t);
		return i && n && We(e, "delete", t, void 0, r), i;
	}
	has(e, t) {
		let n = Reflect.has(e, t);
		return _(t) && nt.has(t) || Ue(e, "has", t), n;
	}
	ownKeys(e) {
		return Ue(e, "iterate", d(e) ? "length" : Be), Reflect.ownKeys(e);
	}
}, ot = class extends it {
	constructor(e = !1) {
		super(!0, e);
	}
	set(e, t) {
		return !0;
	}
	deleteProperty(e, t) {
		return !0;
	}
}, st = /* @__PURE__ */ new at(), ct = /* @__PURE__ */ new ot(), lt = /* @__PURE__ */ new at(!0), ut = (e) => e, dt = (e) => Reflect.getPrototypeOf(e);
function ft(e, t, n) {
	return function(...r) {
		let i = this.__v_raw, a = /* @__PURE__ */ Mt(i), o = f(a), c = e === "entries" || e === Symbol.iterator && o, l = e === "keys" && o, u = i[e](...r), d = n ? ut : t ? Ft : Pt;
		return !t && Ue(a, "iterate", l ? Ve : Be), s(Object.create(u), { next() {
			let { value: e, done: t } = u.next();
			return t ? {
				value: e,
				done: t
			} : {
				value: c ? [d(e[0]), d(e[1])] : d(e),
				done: t
			};
		} });
	};
}
function pt(e) {
	return function(...t) {
		return e === "delete" ? !1 : e === "clear" ? void 0 : this;
	};
}
function mt(e, t) {
	let n = {
		get(n) {
			let r = this.__v_raw, i = /* @__PURE__ */ Mt(r), a = /* @__PURE__ */ Mt(n);
			e || (j(n, a) && Ue(i, "get", n), Ue(i, "get", a));
			let { has: o } = dt(i), s = t ? ut : e ? Ft : Pt;
			if (o.call(i, n)) return s(r.get(n));
			if (o.call(i, a)) return s(r.get(a));
			r !== i && r.get(n);
		},
		get size() {
			let t = this.__v_raw;
			return !e && Ue(/* @__PURE__ */ Mt(t), "iterate", Be), t.size;
		},
		has(t) {
			let n = this.__v_raw, r = /* @__PURE__ */ Mt(n), i = /* @__PURE__ */ Mt(t);
			return e || (j(t, i) && Ue(r, "has", t), Ue(r, "has", i)), t === i ? n.has(t) : n.has(t) || n.has(i);
		},
		forEach(n, r) {
			let i = this, a = i.__v_raw, o = /* @__PURE__ */ Mt(a), s = t ? ut : e ? Ft : Pt;
			return !e && Ue(o, "iterate", Be), a.forEach((e, t) => n.call(r, s(e), s(t), i));
		}
	};
	return s(n, e ? {
		add: pt("add"),
		set: pt("set"),
		delete: pt("delete"),
		clear: pt("clear")
	} : {
		add(e) {
			let n = /* @__PURE__ */ Mt(this), r = dt(n), i = /* @__PURE__ */ Mt(e), a = !t && !/* @__PURE__ */ At(e) && !/* @__PURE__ */ kt(e) ? i : e;
			return r.has.call(n, a) || j(e, a) && r.has.call(n, e) || j(i, a) && r.has.call(n, i) || (n.add(a), We(n, "add", a, a)), this;
		},
		set(e, n) {
			t || /* @__PURE__ */ At(n) || /* @__PURE__ */ kt(n) || (n = /* @__PURE__ */ Mt(n));
			let r = /* @__PURE__ */ Mt(this), { has: i, get: a } = dt(r), o = i.call(r, e);
			o ||= (e = /* @__PURE__ */ Mt(e), i.call(r, e));
			let s = a.call(r, e);
			return r.set(e, n), o ? j(n, s) && We(r, "set", e, n, s) : We(r, "add", e, n), this;
		},
		delete(e) {
			let t = /* @__PURE__ */ Mt(this), { has: n, get: r } = dt(t), i = n.call(t, e);
			i ||= (e = /* @__PURE__ */ Mt(e), n.call(t, e));
			let a = r ? r.call(t, e) : void 0, o = t.delete(e);
			return i && We(t, "delete", e, void 0, a), o;
		},
		clear() {
			let e = /* @__PURE__ */ Mt(this), t = e.size !== 0, n = e.clear();
			return t && We(e, "clear", void 0, void 0, void 0), n;
		}
	}), [
		"keys",
		"values",
		"entries",
		Symbol.iterator
	].forEach((r) => {
		n[r] = ft(r, e, t);
	}), n;
}
function ht(e, t) {
	let n = mt(e, t);
	return (t, r, i) => r === "__v_isReactive" ? !e : r === "__v_isReadonly" ? e : r === "__v_raw" ? t : Reflect.get(u(n, r) && r in t ? n : t, r, i);
}
var gt = { get: /* @__PURE__ */ ht(!1, !1) }, _t = { get: /* @__PURE__ */ ht(!1, !0) }, vt = { get: /* @__PURE__ */ ht(!0, !1) }, yt = /* @__PURE__ */ new WeakMap(), bt = /* @__PURE__ */ new WeakMap(), xt = /* @__PURE__ */ new WeakMap(), St = /* @__PURE__ */ new WeakMap();
function Ct(e) {
	switch (e) {
		case "Object":
		case "Array": return 1;
		case "Map":
		case "Set":
		case "WeakMap":
		case "WeakSet": return 2;
		default: return 0;
	}
}
// @__NO_SIDE_EFFECTS__
function wt(e) {
	return /* @__PURE__ */ kt(e) ? e : Dt(e, !1, st, gt, yt);
}
// @__NO_SIDE_EFFECTS__
function Tt(e) {
	return Dt(e, !1, lt, _t, bt);
}
// @__NO_SIDE_EFFECTS__
function Et(e) {
	return Dt(e, !0, ct, vt, xt);
}
function Dt(e, t, n, r, i) {
	if (!v(e) || e.__v_raw && !(t && e.__v_isReactive) || e.__v_skip || !Object.isExtensible(e)) return e;
	let a = i.get(e);
	if (a) return a;
	let o = Ct(S(e));
	if (o === 0) return e;
	let s = new Proxy(e, o === 2 ? r : n);
	return i.set(e, s), s;
}
// @__NO_SIDE_EFFECTS__
function Ot(e) {
	return /* @__PURE__ */ kt(e) ? /* @__PURE__ */ Ot(e.__v_raw) : !!(e && e.__v_isReactive);
}
// @__NO_SIDE_EFFECTS__
function kt(e) {
	return !!(e && e.__v_isReadonly);
}
// @__NO_SIDE_EFFECTS__
function At(e) {
	return !!(e && e.__v_isShallow);
}
// @__NO_SIDE_EFFECTS__
function jt(e) {
	return e ? !!e.__v_raw : !1;
}
// @__NO_SIDE_EFFECTS__
function Mt(e) {
	let t = e && e.__v_raw;
	return t ? /* @__PURE__ */ Mt(t) : e;
}
function Nt(e) {
	return !u(e, "__v_skip") && Object.isExtensible(e) && M(e, "__v_skip", !0), e;
}
var Pt = (e) => v(e) ? /* @__PURE__ */ wt(e) : e, Ft = (e) => v(e) ? /* @__PURE__ */ Et(e) : e;
// @__NO_SIDE_EFFECTS__
function It(e) {
	return e ? e.__v_isRef === !0 : !1;
}
// @__NO_SIDE_EFFECTS__
function G(e) {
	return Lt(e, !1);
}
function Lt(e, t) {
	return /* @__PURE__ */ It(e) ? e : new Rt(e, t);
}
var Rt = class {
	constructor(e, t) {
		this.dep = new Le(), this.__v_isRef = !0, this.__v_isShallow = !1, this._rawValue = t ? e : /* @__PURE__ */ Mt(e), this._value = t ? e : Pt(e), this.__v_isShallow = t;
	}
	get value() {
		return this.dep.track(), this._value;
	}
	set value(e) {
		let t = this._rawValue, n = this.__v_isShallow || /* @__PURE__ */ At(e) || /* @__PURE__ */ kt(e);
		e = n ? e : /* @__PURE__ */ Mt(e), j(e, t) && (this._rawValue = e, this._value = n ? e : Pt(e), this.dep.trigger());
	}
};
function zt(e) {
	return /* @__PURE__ */ It(e) ? e.value : e;
}
var Bt = {
	get: (e, t, n) => t === "__v_raw" ? e : zt(Reflect.get(e, t, n)),
	set: (e, t, n, r) => {
		let i = e[t];
		return /* @__PURE__ */ It(i) && !/* @__PURE__ */ It(n) ? (i.value = n, !0) : Reflect.set(e, t, n, r);
	}
};
function Vt(e) {
	return /* @__PURE__ */ Ot(e) ? e : new Proxy(e, Bt);
}
var Ht = class {
	constructor(e, t, n) {
		this.fn = e, this.setter = t, this._value = void 0, this.dep = new Le(this), this.__v_isRef = !0, this.deps = void 0, this.depsTail = void 0, this.flags = 16, this.globalVersion = Fe - 1, this.next = void 0, this.effect = this, this.__v_isReadonly = !t, this.isSSR = n;
	}
	notify() {
		if (this.flags |= 16, !(this.flags & 8) && V !== this) return we(this, !0), !0;
	}
	get value() {
		let e = this.dep.track();
		return ke(this), e && (e.version = this.dep.version), this._value;
	}
	set value(e) {
		this.setter && this.setter(e);
	}
};
// @__NO_SIDE_EFFECTS__
function Ut(e, t, n = !1) {
	let r, i;
	return h(e) ? r = e : (r = e.get, i = e.set), new Ht(r, i, n);
}
var Wt = {}, Gt = /* @__PURE__ */ new WeakMap(), Kt = void 0;
function qt(e, t = !1, n = Kt) {
	if (n) {
		let t = Gt.get(n);
		t || Gt.set(n, t = []), t.push(e);
	}
}
function Jt(e, n, i = t) {
	let { immediate: a, deep: o, once: s, scheduler: l, augmentJob: u, call: f } = i, p = (e) => o ? e : /* @__PURE__ */ At(e) || o === !1 || o === 0 ? Yt(e, 1) : Yt(e), m, g, _, v, y = !1, b = !1;
	if (/* @__PURE__ */ It(e) ? (g = () => e.value, y = /* @__PURE__ */ At(e)) : /* @__PURE__ */ Ot(e) ? (g = () => p(e), y = !0) : d(e) ? (b = !0, y = e.some((e) => /* @__PURE__ */ Ot(e) || /* @__PURE__ */ At(e)), g = () => e.map((e) => {
		if (/* @__PURE__ */ It(e)) return e.value;
		if (/* @__PURE__ */ Ot(e)) return p(e);
		if (h(e)) return f ? f(e, 2) : e();
	})) : g = h(e) ? n ? f ? () => f(e, 2) : e : () => {
		if (_) {
			Ne();
			try {
				_();
			} finally {
				Pe();
			}
		}
		let t = Kt;
		Kt = m;
		try {
			return f ? f(e, 3, [v]) : e(v);
		} finally {
			Kt = t;
		}
	} : r, n && o) {
		let e = g, t = o === !0 ? Infinity : o;
		g = () => Yt(e(), t);
	}
	let x = ve(), S = () => {
		m.stop(), x && x.active && c(x.effects, m);
	};
	if (s && n) {
		let e = n;
		n = (...t) => {
			let n = e(...t);
			return S(), n;
		};
	}
	let C = b ? Array(e.length).fill(Wt) : Wt, w = (e) => {
		if (m.flags & 1 && (m.dirty || e)) {
			if (n) {
				let t = m.run();
				if (e || o || y || (b ? t.some((e, t) => j(e, C[t])) : j(t, C))) {
					_ && _();
					let e = Kt;
					Kt = m;
					try {
						let e = [
							t,
							C === Wt ? void 0 : b && C[0] === Wt ? [] : C,
							v
						];
						C = t, f ? f(n, 3, e) : n(...e);
					} finally {
						Kt = e;
					}
				}
			} else m.run();
		}
	};
	return u && u(w), m = new be(g), m.scheduler = l ? () => l(w, !1) : w, v = (e) => qt(e, !1, m), _ = m.onStop = () => {
		let e = Gt.get(m);
		if (e) {
			if (f) f(e, 4);
			else for (let t of e) t();
			Gt.delete(m);
		}
	}, n ? a ? w(!0) : C = m.run() : l ? l(w.bind(null, !0), !0) : m.run(), S.pause = m.pause.bind(m), S.resume = m.resume.bind(m), S.stop = S, S;
}
function Yt(e, t = Infinity, n) {
	if (t <= 0 || !v(e) || e.__v_skip || (n ||= /* @__PURE__ */ new Map(), (n.get(e) || 0) >= t)) return e;
	if (n.set(e, t), t--, /* @__PURE__ */ It(e)) Yt(e.value, t, n);
	else if (d(e)) for (let r = 0; r < e.length; r++) Yt(e[r], t, n);
	else if (p(e) || f(e)) e.forEach((e) => {
		Yt(e, t, n);
	});
	else if (C(e)) {
		for (let r in e) Yt(e[r], t, n);
		for (let r of Object.getOwnPropertySymbols(e)) Object.prototype.propertyIsEnumerable.call(e, r) && Yt(e[r], t, n);
	}
	return e;
}
// node_modules/@vue/runtime-core/dist/runtime-core.esm-bundler.js
function Xt(e, t, n, r) {
	try {
		return r ? e(...r) : e();
	} catch (e) {
		Qt(e, t, n);
	}
}
function Zt(e, t, n, r) {
	if (h(e)) {
		let i = Xt(e, t, n, r);
		return i && y(i) && i.catch((e) => {
			Qt(e, t, n);
		}), i;
	}
	if (d(e)) {
		let i = [];
		for (let a = 0; a < e.length; a++) i.push(Zt(e[a], t, n, r));
		return i;
	}
}
function Qt(e, n, r, i = !0) {
	let a = n ? n.vnode : null, { errorHandler: o, throwUnhandledErrorInProduction: s } = n && n.appContext.config || t;
	if (n) {
		let t = n.parent, i = n.proxy, a = `https://vuejs.org/error-reference/#runtime-${r}`;
		for (; t;) {
			let n = t.ec;
			if (n) {
				for (let t = 0; t < n.length; t++) if (n[t](e, i, a) === !1) return;
			}
			t = t.parent;
		}
		if (o) {
			Ne(), Xt(o, null, 10, [
				e,
				i,
				a
			]), Pe();
			return;
		}
	}
	$t(e, r, a, i, s);
}
function $t(e, t, n, r = !0, i = !1) {
	if (i) throw e;
	console.error(e);
}
var en = [], tn = -1, nn = [], rn = null, an = 0, on = /* @__PURE__ */ Promise.resolve(), sn = null;
function cn(e) {
	let t = sn || on;
	return e ? t.then(this ? e.bind(this) : e) : t;
}
function ln(e) {
	let t = tn + 1, n = en.length;
	for (; t < n;) {
		let r = t + n >>> 1, i = en[r], a = hn(i);
		a < e || a === e && i.flags & 2 ? t = r + 1 : n = r;
	}
	return t;
}
function un(e) {
	if (!(e.flags & 1)) {
		let t = hn(e), n = en[en.length - 1];
		!n || !(e.flags & 2) && t >= hn(n) ? en.push(e) : en.splice(ln(t), 0, e), e.flags |= 1, dn();
	}
}
function dn() {
	sn ||= on.then(gn);
}
function fn(e) {
	if (!d(e)) rn && e.id === -1 ? rn.splice(an + 1, 0, e) : e.flags & 1 || (nn.push(e), e.flags |= 1);
	else for (let t = 0; t < e.length; t++) nn.push(e[t]);
	dn();
}
function pn(e, t, n = tn + 1) {
	for (; n < en.length; n++) {
		let t = en[n];
		if (t && t.flags & 2) {
			if (e && t.id !== e.uid) continue;
			en.splice(n, 1), n--, t.flags & 4 && (t.flags &= -2), t(), t.flags & 4 || (t.flags &= -2);
		}
	}
}
function mn(e) {
	if (nn.length) {
		let e = [...new Set(nn)].sort((e, t) => hn(e) - hn(t));
		if (nn.length = 0, rn) {
			for (let t = 0; t < e.length; t++) rn.push(e[t]);
			return;
		}
		for (rn = e, an = 0; an < rn.length; an++) {
			let e = rn[an];
			e.flags & 4 && (e.flags &= -2), e.flags & 8 || e(), e.flags &= -2;
		}
		rn = null, an = 0;
	}
}
var hn = (e) => e.id == null ? e.flags & 2 ? -1 : Infinity : e.id;
function gn(e) {
	try {
		for (tn = 0; tn < en.length; tn++) {
			let e = en[tn];
			e && !(e.flags & 8) && (e.flags & 4 && (e.flags &= -2), Xt(e, e.i, e.i ? 15 : 14), e.flags & 4 || (e.flags &= -2));
		}
	} finally {
		for (; tn < en.length; tn++) {
			let e = en[tn];
			e && (e.flags &= -2);
		}
		tn = -1, en.length = 0, mn(e), sn = null, (en.length || nn.length) && gn(e);
	}
}
var _n = null, vn = null;
function yn(e) {
	let t = _n;
	return _n = e, vn = e && e.type.__scopeId || null, t;
}
function bn(e, t = _n, n) {
	if (!t || e._n) return e;
	let r = (...n) => {
		r._d && di(-1);
		let i = yn(t), a = si.length, o;
		try {
			o = e(...n);
		} finally {
			for (let e = si.length; e > a; e--) li();
			yn(i), r._d && di(1);
		}
		return o;
	};
	return r._n = !0, r._c = !0, r._d = !0, r;
}
function K(e, n) {
	if (_n === null) return e;
	let r = Ki(_n), i = e.dirs ||= [];
	for (let e = 0; e < n.length; e++) {
		let [a, o, s, c = t] = n[e];
		a && (h(a) && (a = {
			mounted: a,
			updated: a
		}), a.deep && Yt(o), i.push({
			dir: a,
			instance: r,
			value: o,
			oldValue: void 0,
			arg: s,
			modifiers: c
		}));
	}
	return e;
}
function xn(e, t, n, r) {
	let i = e.dirs, a = t && t.dirs;
	for (let o = 0; o < i.length; o++) {
		let s = i[o];
		a && (s.oldValue = a[o].value);
		let c = s.dir[r];
		c && (Ne(), Zt(c, n, 8, [
			e.el,
			s,
			e,
			t
		]), Pe());
	}
}
function Sn(e, t, n = !1) {
	let r = Ni();
	if (r || gr) {
		let i = gr ? gr._context.provides : r ? r.parent == null || r.ce ? r.vnode.appContext && r.vnode.appContext.provides : r.parent.provides : void 0;
		if (i && e in i) return i[e];
		if (arguments.length > 1) return n && h(t) ? t.call(r && r.proxy) : t;
	}
}
var Cn = /* @__PURE__ */ Symbol.for("v-scx"), wn = () => Sn(Cn);
function Tn(e, t) {
	return Dn(e, null, t);
}
function En(e, t, n) {
	return Dn(e, t, n);
}
function Dn(e, n, i = t) {
	let { immediate: a, deep: o, flush: c, once: l } = i, u = s({}, i), d = n && a || !n && c !== "post", f;
	if (zi) {
		if (c === "sync") {
			let e = wn();
			f = e.__watcherHandles ||= [];
		} else if (!d) {
			let e = () => {};
			return e.stop = r, e.resume = r, e.pause = r, e;
		}
	}
	let p = Mi;
	u.call = (e, t, n) => Zt(e, p, t, n);
	let m = !1;
	c === "post" ? u.scheduler = (e) => {
		Gr(e, p && p.suspense);
	} : c !== "sync" && (m = !0, u.scheduler = (e, t) => {
		t ? e() : un(e);
	}), u.augmentJob = (e) => {
		n && (e.flags |= 4), m && (e.flags |= 2, p && (e.id = p.uid, e.i = p));
	};
	let h = Jt(e, n, u);
	return zi && (f ? f.push(h) : d && h()), h;
}
var On = /* @__PURE__ */ new WeakMap(), kn = /* @__PURE__ */ Symbol("_vte"), An = (e) => e.__isTeleport, jn = (e) => e && (e.disabled || e.disabled === ""), Mn = (e) => e && (e.defer || e.defer === ""), Nn = (e) => typeof SVGElement < "u" && e instanceof SVGElement, Pn = (e) => typeof MathMLElement == "function" && e instanceof MathMLElement, Fn = (e, t) => {
	let n = e && e.to;
	return g(n) ? t ? t(n) : null : n;
}, In = {
	name: "Teleport",
	__isTeleport: !0,
	process(e, t, n, r, i, a, o, s, c, l) {
		let { mc: u, pc: d, pbc: f, o: { insert: p, querySelector: m, createText: h, createComment: g, parentNode: _ } } = l, v = jn(t.props), { dynamicChildren: y } = t, b = (e, t, n) => {
			e.shapeFlag & 16 && u(e.children, t, n, i, a, o, s, c);
		}, x = (e = t) => {
			let n = jn(e.props), r = e.target = Fn(e.props, m), a = Vn(r, e, h, p);
			r && (o !== "svg" && Nn(r) ? o = "svg" : o !== "mathml" && Pn(r) && (o = "mathml"), i && i.isCE && (i.ce._teleportTargets || (i.ce._teleportTargets = /* @__PURE__ */ new Set())).add(r), n || (b(e, r, a), Bn(e, !1)));
		}, S = (e) => {
			let t = () => {
				if (On.get(e) === t) {
					if (On.delete(e), jn(e.props)) {
						let t = _(e.el) || n;
						b(e, t, e.anchor), Bn(e, !0);
					}
					x(e);
				}
			};
			On.set(e, t), Gr(t, a);
		};
		if (e == null) {
			let e = t.el = h(""), i = t.anchor = h("");
			if (p(e, n, r), p(i, n, r), Mn(t.props) || a && a.pendingBranch) {
				S(t);
				return;
			}
			v && (b(t, n, i), Bn(t, !0)), x();
		} else {
			t.el = e.el;
			let r = t.anchor = e.anchor, u = On.get(e);
			if (u) {
				u.flags |= 8, On.delete(e), S(t);
				return;
			}
			t.targetStart = e.targetStart;
			let p = t.target = e.target, h = t.targetAnchor = e.targetAnchor, g = jn(e.props), _ = g ? n : p, b = g ? r : h;
			if (o === "svg" || Nn(p) ? o = "svg" : (o === "mathml" || Pn(p)) && (o = "mathml"), y ? (f(e.dynamicChildren, y, _, i, a, o, s), Zr(e, t, !0)) : c || d(e, t, _, b, i, a, o, s, !1), v) g ? t.props && e.props && t.props.to !== e.props.to && (t.props.to = e.props.to) : Ln(t, n, r, l, 1);
			else if ((t.props && t.props.to) !== (e.props && e.props.to)) {
				let e = Fn(t.props, m);
				e && (t.target = e, Ln(t, e, null, l, 0));
			} else g && Ln(t, p, h, l, 1);
			Bn(t, v);
		}
	},
	remove(e, t, n, { um: r, o: { remove: i } }, a) {
		let { shapeFlag: o, children: s, anchor: c, targetStart: l, targetAnchor: u, target: d, props: f } = e, p = jn(f), m = a || !p, h = On.get(e);
		if (h && (h.flags |= 8, On.delete(e)), d && (i(l), i(u)), a && i(c), !h && (p || d) && o & 16) for (let e = 0; e < s.length; e++) {
			let i = s[e];
			r(i, t, n, m, !!i.dynamicChildren);
		}
	},
	move: Ln,
	hydrate: Rn
};
function Ln(e, t, n, { o: { insert: r }, m: i }, a = 2) {
	a === 0 && r(e.targetAnchor, t, n);
	let { el: o, anchor: s, shapeFlag: c, children: l, props: u } = e, d = a === 2;
	if (d && r(o, t, n), !On.has(e) && (!d || jn(u)) && c & 16) for (let e = 0; e < l.length; e++) i(l[e], t, n, 2);
	d && r(s, t, n);
}
function Rn(e, t, n, r, i, a, { o: { nextSibling: o, parentNode: s, querySelector: c, insert: l, createText: u } }, d) {
	function f(e, n) {
		let r = n;
		for (; r;) {
			if (r && r.nodeType === 8) {
				if (r.data === "teleport start anchor") t.targetStart = r;
				else if (r.data === "teleport anchor") {
					t.targetAnchor = r, e._lpa = t.targetAnchor && o(t.targetAnchor);
					break;
				}
			}
			r = o(r);
		}
	}
	function p(e, t) {
		t.anchor = d(o(e), t, s(e), n, r, i, a);
	}
	let m = t.target = Fn(t.props, c), h = jn(t.props);
	if (m) {
		let c = m._lpa || m.firstChild;
		t.shapeFlag & 16 && (h ? (p(e, t), f(m, c), t.targetAnchor || Vn(m, t, u, l, s(e) === m ? e : null)) : (t.anchor = o(e), f(m, c), t.targetAnchor || Vn(m, t, u, l), d(c && o(c), t, m, n, r, i, a))), Bn(t, h);
	} else h && t.shapeFlag & 16 && (p(e, t), t.targetStart = e, t.targetAnchor = o(e));
	return t.anchor && o(t.anchor);
}
var zn = In;
function Bn(e, t) {
	let n = e.ctx;
	if (n && n.ut) {
		let r, i;
		for (t ? (r = e.el, i = e.anchor) : (r = e.targetStart, i = e.targetAnchor); r && r !== i;) r.nodeType === 1 && r.setAttribute("data-v-owner", n.uid), r = r.nextSibling;
		n.ut();
	}
}
function Vn(e, t, n, r, i = null) {
	let a = t.targetStart = n(""), o = t.targetAnchor = n("");
	return a[kn] = o, e && (r(a, e, i), r(o, e, i)), o;
}
var Hn = /* @__PURE__ */ Symbol("_leaveCb");
function Un(e) {
	let t = e[0];
	if (e.length > 1) {
		for (let n of e) if (n.type !== ai) {
			t = n;
			break;
		}
	}
	return t;
}
function Wn(e) {
	if (!$n(e)) return An(e.type) && e.children ? Un(e.children) : e;
	if (e.component) return e.component.subTree;
	let { shapeFlag: t, children: n } = e;
	if (n) {
		if (t & 16) return n[0];
		if (t & 32 && h(n.default)) return n.default();
	}
}
function Gn(e, t) {
	if (e.shapeFlag & 6 && e.component) {
		e.transition = t;
		let n = e.component.subTree;
		Gn(An(n.type) && Wn(n) || n, t);
	} else e.shapeFlag & 128 ? (e.ssContent.transition = t.clone(e.ssContent), e.ssFallback.transition = t.clone(e.ssFallback)) : e.transition = t;
}
// @__NO_SIDE_EFFECTS__
function Kn(e, t) {
	return h(e) ? /* @__PURE__ */ s({ name: e.name }, t, { setup: e }) : e;
}
function qn(e) {
	e.ids = [
		e.ids[0] + e.ids[2]++ + "-",
		0,
		0
	];
}
function Jn(e, t) {
	let n;
	return !!((n = Object.getOwnPropertyDescriptor(e, t)) && !n.configurable);
}
var Yn = /* @__PURE__ */ new WeakMap();
function Xn(e, n, r, a, o = !1) {
	if (d(e)) {
		e.forEach((e, t) => Xn(e, n && (d(n) ? n[t] : n), r, a, o));
		return;
	}
	if (Qn(a) && !o) {
		a.shapeFlag & 512 && a.type.__asyncResolved && a.component.subTree.component && Xn(e, n, r, a.component.subTree);
		return;
	}
	let s = a.shapeFlag & 4 ? Ki(a.component) : a.el, l = o ? null : s, { i: f, r: p } = e, m = n && n.r, _ = f.refs === t ? f.refs = {} : f.refs, v = f.setupState, y = /* @__PURE__ */ Mt(v), b = v === t ? i : (e) => !Jn(_, e) && u(y, e), x = (e, t) => !(t && Jn(_, t));
	if (m != null && m !== p) {
		if (Zn(n), g(m)) _[m] = null, b(m) && (v[m] = null);
		else if (/* @__PURE__ */ It(m)) {
			let e = n;
			x(m, e.k) && (m.value = null), e.k && (_[e.k] = null);
		}
	}
	if (h(p)) Xt(p, f, 12, [l, _]);
	else {
		let t = g(p), n = /* @__PURE__ */ It(p);
		if (t || n) {
			let i = () => {
				if (e.f) {
					let n = t ? b(p) ? v[p] : _[p] : x(p) || !e.k ? p.value : _[e.k];
					if (o) d(n) && c(n, s);
					else if (d(n)) n.includes(s) || n.push(s);
					else if (t) _[p] = [s], b(p) && (v[p] = _[p]);
					else {
						let t = [s];
						x(p, e.k) && (p.value = t), e.k && (_[e.k] = t);
					}
				} else t ? (_[p] = l, b(p) && (v[p] = l)) : n && (x(p, e.k) && (p.value = l), e.k && (_[e.k] = l));
			};
			if (l) {
				let t = () => {
					i(), Yn.delete(e);
				};
				t.id = -1, Yn.set(e, t), Gr(t, r);
			} else Zn(e), i();
		}
	}
}
function Zn(e) {
	let t = Yn.get(e);
	t && (t.flags |= 8, Yn.delete(e));
}
ie().requestIdleCallback, ie().cancelIdleCallback;
var Qn = (e) => !!e.type.__asyncLoader, $n = (e) => e.type.__isKeepAlive;
function er(e, t, n = Mi, r = !1) {
	if (n) {
		let i = n[e] || (n[e] = []), a = t.__weh ||= (...r) => {
			Ne();
			let i = Ii(n), a = Zt(t, n, e, r);
			return i(), Pe(), a;
		};
		return r ? i.unshift(a) : i.push(a), a;
	}
}
var tr = (e) => (t, n = Mi) => {
	zi && e !== "sp" || er(e, (...e) => t(...e), n);
}, nr = tr("m"), rr = tr("bum"), ir = "components", ar = /* @__PURE__ */ Symbol.for("v-ndc");
function or(e) {
	return g(e) ? sr(ir, e, !1) || e : e || ar;
}
function sr(e, t, n = !0, r = !1) {
	let i = _n || Mi;
	if (i) {
		let n = i.type;
		if (e === ir) {
			let e = qi(n, !1);
			if (e && (e === t || e === D(t) || e === te(D(t)))) return n;
		}
		let a = cr(i[e] || n[e], t) || cr(i.appContext[e], t);
		return !a && r ? n : a;
	}
}
function cr(e, t) {
	return e && (e[t] || e[D(t)] || e[te(D(t))]);
}
function q(e, t, n, r) {
	let i, a = n && n[r], o = d(e);
	if (o || g(e)) {
		let n = o && /* @__PURE__ */ Ot(e), r = !1, s = !1;
		n && (r = !/* @__PURE__ */ At(e), s = /* @__PURE__ */ kt(e), e = Ke(e)), i = Array(e.length);
		for (let n = 0, o = e.length; n < o; n++) i[n] = t(r ? s ? Ft(Pt(e[n])) : Pt(e[n]) : e[n], n, void 0, a && a[n]);
	} else if (typeof e == "number") {
		i = Array(e);
		for (let n = 0; n < e; n++) i[n] = t(n + 1, n, void 0, a && a[n]);
	} else if (v(e)) {
		if (e[Symbol.iterator]) i = Array.from(e, (e, n) => t(e, n, void 0, a && a[n]));
		else {
			let n = Object.keys(e);
			i = Array(n.length);
			for (let r = 0, o = n.length; r < o; r++) {
				let o = n[r];
				i[r] = t(e[o], o, r, a && a[r]);
			}
		}
	} else i = [];
	return n && (n[r] = i), i;
}
var lr = (e) => e ? Ri(e) ? Ki(e) : lr(e.parent) : null, ur = /* @__PURE__ */ s(/* @__PURE__ */ Object.create(null), {
	$: (e) => e,
	$el: (e) => e.vnode.el,
	$data: (e) => e.data,
	$props: (e) => e.props,
	$attrs: (e) => e.attrs,
	$slots: (e) => e.slots,
	$refs: (e) => e.refs,
	$parent: (e) => lr(e.parent),
	$root: (e) => lr(e.root),
	$host: (e) => e.ce,
	$emit: (e) => e.emit,
	$options: (e) => e.type,
	$forceUpdate: (e) => e.f ||= () => {
		un(e.update);
	},
	$nextTick: (e) => e.n ||= cn.bind(e.proxy),
	$watch: (e) => r
}), dr = (e, n) => e !== t && !e.__isScriptSetup && u(e, n), fr = {
	get({ _: e }, n) {
		if (n === "__v_skip") return !0;
		let { ctx: r, setupState: i, data: a, props: o, accessCache: s, type: c, appContext: l } = e;
		if (n[0] !== "$") {
			let e = s[n];
			if (e !== void 0) switch (e) {
				case 1: return i[n];
				case 2: return a[n];
				case 4: return r[n];
				case 3: return o[n];
			}
			else if (dr(i, n)) return s[n] = 1, i[n];
			else if (u(o, n)) return s[n] = 3, o[n];
			else if (r !== t && u(r, n)) return s[n] = 4, r[n];
			else s[n] = 0;
		}
		let d = ur[n], f, p;
		if (d) return n === "$attrs" && Ue(e.attrs, "get", ""), d(e);
		if ((f = c.__cssModules) && (f = f[n])) return f;
		if (r !== t && u(r, n)) return s[n] = 4, r[n];
		if (p = l.config.globalProperties, u(p, n)) return p[n];
	},
	set({ _: e }, t, n) {
		let { data: r, setupState: i, ctx: a } = e;
		return dr(i, t) ? (i[t] = n, !0) : u(e.props, t) || t[0] === "$" && t.slice(1) in e ? !1 : (a[t] = n, !0);
	},
	has({ _: { data: e, setupState: t, accessCache: n, ctx: r, appContext: i, props: a, type: o } }, s) {
		let c;
		return !!(n[s] || dr(t, s) || u(a, s) || u(r, s) || u(ur, s) || u(i.config.globalProperties, s) || (c = o.__cssModules) && c[s]);
	},
	defineProperty(e, t, n) {
		return n.get == null ? u(n, "value") && this.set(e, t, n.value, null) : e._.accessCache[t] = 0, Reflect.defineProperty(e, t, n);
	}
};
function pr() {
	return {
		app: null,
		config: {
			isNativeTag: i,
			performance: !1,
			globalProperties: {},
			optionMergeStrategies: {},
			errorHandler: void 0,
			warnHandler: void 0,
			compilerOptions: {}
		},
		mixins: [],
		components: {},
		directives: {},
		provides: /* @__PURE__ */ Object.create(null),
		optionsCache: /* @__PURE__ */ new WeakMap(),
		propsCache: /* @__PURE__ */ new WeakMap(),
		emitsCache: /* @__PURE__ */ new WeakMap()
	};
}
var mr = 0;
function hr(e, t) {
	return function(n, r = null) {
		h(n) || (n = s({}, n)), r != null && !v(r) && (r = null);
		let i = pr(), a = /* @__PURE__ */ new WeakSet(), o = [], c = !1, l = i.app = {
			_uid: mr++,
			_component: n,
			_props: r,
			_container: null,
			_context: i,
			_instance: null,
			version: Yi,
			get config() {
				return i.config;
			},
			set config(e) {},
			use(e, ...t) {
				return a.has(e) || (e && h(e.install) ? (a.add(e), e.install(l, ...t)) : h(e) && (a.add(e), e(l, ...t))), l;
			},
			mixin(e) {
				return l;
			},
			component(e, t) {
				return t ? (i.components[e] = t, l) : i.components[e];
			},
			directive(e, t) {
				return t ? (i.directives[e] = t, l) : i.directives[e];
			},
			mount(a, o, s) {
				if (!c) {
					let u = l._ceVNode || vi(n, r);
					return u.appContext = i, s === !0 ? s = "svg" : s === !1 && (s = void 0), o && t ? t(u, a) : e(u, a, s), c = !0, l._container = a, a.__vue_app__ = l, Ki(u.component);
				}
			},
			onUnmount(e) {
				o.push(e);
			},
			unmount() {
				c && (Zt(o, l._instance, 16), e(null, l._container), delete l._container.__vue_app__);
			},
			provide(e, t) {
				return i.provides[e] = t, l;
			},
			runWithContext(e) {
				let t = gr;
				gr = l;
				try {
					return e();
				} finally {
					gr = t;
				}
			}
		};
		return l;
	};
}
var gr = null, _r = (e, t) => t === "modelValue" || t === "model-value" ? e.modelModifiers : e[`${t}Modifiers`] || e[`${D(t)}Modifiers`] || e[`${k(t)}Modifiers`];
function vr(e, n, ...r) {
	if (e.isUnmounted) return;
	let i = e.vnode.props || t, a = r, o = n.startsWith("update:"), s = o && _r(i, n.slice(7));
	s && (s.trim && (a = r.map((e) => g(e) ? e.trim() : e)), s.number && (a = a.map(re)));
	let c, l = i[c = A(n)] || i[c = A(D(n))];
	!l && o && (l = i[c = A(k(n))]), l && Zt(l, e, 6, a);
	let u = i[c + "Once"];
	if (u) {
		if (!e.emitted) e.emitted = {};
		else if (e.emitted[c]) return;
		e.emitted[c] = !0, Zt(u, e, 6, a);
	}
}
function yr(e, t, n = !1) {
	let r = t.emitsCache, i = r.get(e);
	if (i !== void 0) return i;
	let a = e.emits, o = {};
	return a ? (d(a) ? a.forEach((e) => o[e] = null) : s(o, a), v(e) && r.set(e, o), o) : (v(e) && r.set(e, null), null);
}
function br(e, t) {
	return !e || !a(t) ? !1 : (t = t.slice(2), t = t === "Once" ? t : t.replace(/Once$/, ""), u(e, t[0].toLowerCase() + t.slice(1)) || u(e, k(t)) || u(e, t));
}
function xr(e) {
	let { type: t, vnode: n, proxy: r, withProxy: i, propsOptions: [a], slots: s, attrs: c, emit: l, render: u, renderCache: d, props: f, data: p, setupState: m, ctx: h, inheritAttrs: g } = e, _ = yn(e), v, y;
	try {
		if (n.shapeFlag & 4) {
			let e = i || r, t = e;
			v = wi(u.call(t, e, d, f, m, p, h)), y = c;
		} else {
			let e = t;
			v = wi(e.length > 1 ? e(f, {
				attrs: c,
				slots: s,
				emit: l
			}) : e(f, null)), y = t.props ? c : Sr(c);
		}
	} catch (t) {
		si.length = 0, Qt(t, e, 1), v = vi(ai);
	}
	let b = v;
	if (y && g !== !1) {
		let e = Object.keys(y), { shapeFlag: t } = b;
		e.length && t & 7 && (a && e.some(o) && (y = Cr(y, a)), b = xi(b, y, !1, !0));
	}
	return n.dirs && (b = xi(b, null, !1, !0), b.dirs = b.dirs ? b.dirs.concat(n.dirs) : n.dirs), n.transition && Gn(An(b.type) && Wn(b) || b, n.transition), v = b, yn(_), v;
}
var Sr = (e) => {
	let t;
	for (let n in e) (n === "class" || n === "style" || a(n)) && ((t ||= {})[n] = e[n]);
	return t;
}, Cr = (e, t) => {
	let n = {};
	for (let r in e) o(r) && r.slice(9) in t || (n[r] = e[r]);
	return n;
};
function wr(e, t, n) {
	let { props: r, children: i, component: a } = e, { props: o, children: s, patchFlag: c } = t, l = a.emitsOptions;
	if (t.dirs || t.transition) return !0;
	if (n && c >= 0) {
		if (c & 1024) return !0;
		if (c & 16) return r ? Tr(r, o, l) : !!o;
		if (c & 8) {
			let e = t.dynamicProps;
			for (let t = 0; t < e.length; t++) {
				let n = e[t];
				if (Er(o, r, n) && !br(l, n)) return !0;
			}
		}
	} else return (i || s) && (!s || !s.$stable) ? !0 : r === o ? !1 : r ? !o || Tr(r, o, l) : !!o;
	return !1;
}
function Tr(e, t, n) {
	let r = Object.keys(t);
	if (r.length !== Object.keys(e).length) return !0;
	for (let i = 0; i < r.length; i++) {
		let a = r[i];
		if (Er(t, e, a) && !br(n, a)) return !0;
	}
	return !1;
}
function Er(e, t, n) {
	let r = e[n], i = t[n];
	return n === "style" && v(r) && v(i) ? !L(r, i) : r !== i;
}
function Dr({ vnode: e, parent: t, suspense: n }, r) {
	for (; t;) {
		let n = t.subTree;
		if (n.suspense && n.suspense.activeBranch === e && (n.suspense.vnode.el = n.el = r, e = n), n === e) (e = t.vnode).el = r, t = t.parent;
		else break;
	}
	n && n.activeBranch === e && (n.vnode.el = r);
}
var Or = {}, kr = () => Object.create(Or), Ar = (e) => Object.getPrototypeOf(e) === Or;
function jr(e, t, n, r = !1) {
	let i = {}, a = kr();
	e.propsDefaults = /* @__PURE__ */ Object.create(null), Nr(e, t, i, a);
	for (let t in e.propsOptions[0]) t in i || (i[t] = void 0);
	e.props = n ? r ? i : /* @__PURE__ */ Tt(i) : e.type.props ? i : a, e.attrs = a;
}
function Mr(e, t, n, r) {
	let { props: i, attrs: a, vnode: { patchFlag: o } } = e, s = /* @__PURE__ */ Mt(i), [c] = e.propsOptions, l = !1;
	if ((r || o > 0) && !(o & 16)) {
		if (o & 8) {
			let n = e.vnode.dynamicProps;
			for (let r = 0; r < n.length; r++) {
				let o = n[r];
				if (br(e.emitsOptions, o)) continue;
				let d = t[o];
				if (c) {
					if (u(a, o)) d !== a[o] && (a[o] = d, l = !0);
					else {
						let t = D(o);
						i[t] = Pr(c, s, t, d, e, !1);
					}
				} else d !== a[o] && (a[o] = d, l = !0);
			}
		}
	} else {
		Nr(e, t, i, a) && (l = !0);
		let r;
		for (let a in s) t && (u(t, a) || (r = k(a)) !== a && u(t, r)) || (c ? n && (n[a] !== void 0 || n[r] !== void 0) && (i[a] = Pr(c, s, a, void 0, e, !0)) : delete i[a]);
		if (a !== s) for (let e in a) t && u(t, e) || (delete a[e], l = !0);
	}
	l && We(e.attrs, "set", "");
}
function Nr(e, n, r, i) {
	let [a, o] = e.propsOptions, s = !1, c;
	if (n) for (let t in n) {
		if (T(t)) continue;
		let l = n[t], d;
		a && u(a, d = D(t)) ? !o || !o.includes(d) ? r[d] = l : (c ||= {})[d] = l : br(e.emitsOptions, t) || t in i && l === i[t] || (i[t] = l, s = !0);
	}
	if (o) {
		let n = /* @__PURE__ */ Mt(r), i = c || t;
		for (let t = 0; t < o.length; t++) {
			let s = o[t];
			r[s] = Pr(a, n, s, i[s], e, !u(i, s));
		}
	}
	return s;
}
function Pr(e, t, n, r, i, a) {
	let o = e[n];
	if (o != null) {
		let e = u(o, "default");
		if (e && r === void 0) {
			let e = o.default;
			if (o.type !== Function && !o.skipFactory && h(e)) {
				let { propsDefaults: a } = i;
				if (n in a) r = a[n];
				else {
					let o = Ii(i);
					r = a[n] = e.call(null, t), o();
				}
			} else r = e;
			i.ce && i.ce._setProp(n, r);
		}
		o[0] && (a && !e ? r = !1 : o[1] && (r === "" || r === k(n)) && (r = !0));
	}
	return r;
}
function Fr(e, r, i = !1) {
	let a = r.propsCache, o = a.get(e);
	if (o) return o;
	let c = e.props, l = {}, f = [];
	if (!c) return v(e) && a.set(e, n), n;
	if (d(c)) for (let e = 0; e < c.length; e++) {
		let n = D(c[e]);
		Ir(n) && (l[n] = t);
	}
	else if (c) for (let e in c) {
		let t = D(e);
		if (Ir(t)) {
			let n = c[e], r = l[t] = d(n) || h(n) ? { type: n } : s({}, n), i = r.type, a = !1, o = !0;
			if (d(i)) for (let e = 0; e < i.length; ++e) {
				let t = i[e], n = h(t) && t.name;
				if (n === "Boolean") {
					a = !0;
					break;
				}
				n === "String" && (o = !1);
			}
			else a = h(i) && i.name === "Boolean";
			r[0] = a, r[1] = o, (a || u(r, "default")) && f.push(t);
		}
	}
	let p = [l, f];
	return v(e) && a.set(e, p), p;
}
function Ir(e) {
	return e[0] !== "$" && !T(e);
}
var Lr = (e) => e === "_" || e === "_ctx" || e === "$stable", Rr = (e) => d(e) ? e.map(wi) : [wi(e)], zr = (e, t, n) => {
	if (t._n) return t;
	let r = bn((...e) => Rr(t(...e)), n);
	return r._c = !1, r;
}, Br = (e, t, n) => {
	let r = e._ctx;
	for (let n in e) {
		if (Lr(n)) continue;
		let i = e[n];
		if (h(i)) t[n] = zr(n, i, r);
		else if (i != null) {
			let e = Rr(i);
			t[n] = () => e;
		}
	}
}, Vr = (e, t) => {
	let n = Rr(t);
	e.slots.default = () => n;
}, Hr = (e, t, n) => {
	for (let r in t) (n || !Lr(r)) && (e[r] = t[r]);
}, Ur = (e, t, n) => {
	let r = e.slots = kr();
	if (e.vnode.shapeFlag & 32) {
		let e = t._;
		e ? (Hr(r, t, n), n && M(r, "_", e, !0)) : Br(t, r);
	} else t && Vr(e, t);
}, Wr = (e, n, r) => {
	let { vnode: i, slots: a } = e, o = !0, s = t;
	if (i.shapeFlag & 32) {
		let e = n._;
		e ? r && e === 1 ? o = !1 : Hr(a, n, r) : (o = !n.$stable, Br(n, a)), s = n;
	} else n && (Vr(e, n), s = { default: 1 });
	if (o) for (let e in a) !Lr(e) && s[e] == null && delete a[e];
}, Gr = ri;
function Kr(e) {
	return qr(e);
}
function qr(e, i) {
	let a = ie();
	a.__VUE__ = !0;
	let { insert: o, remove: s, patchProp: c, createElement: l, createText: u, createComment: d, setText: f, setElementText: p, parentNode: m, nextSibling: h, setScopeId: g = r, insertStaticContent: _ } = e, v = (e, t, r, i = null, a = null, o = null, s = void 0, c = null, l = !!t.dynamicChildren) => {
		if (e === t) return;
		e && !hi(e, t) && (i = fe(e), le(e, a, o, !0), e = null), t.patchFlag === -2 && (l = !1, t.dynamicChildren = null), t.dynamicChildren && e && e.dynamicChildren && e.dynamicChildren.hasOnce && (t.dynamicChildren === n && (t.dynamicChildren = []), t.dynamicChildren.hasOnce = !0);
		let { type: u, ref: d, shapeFlag: f } = t;
		switch (u) {
			case ii:
				y(e, t, r, i);
				break;
			case ai:
				b(e, t, r, i);
				break;
			case oi:
				e ?? x(t, r, i, s);
				break;
			case J:
				A(e, t, r, i, a, o, s, c, l);
				break;
			default: f & 1 ? w(e, t, r, i, a, o, s, c, l) : f & 6 ? j(e, t, r, i, a, o, s, c, l) : (f & 64 || f & 128) && u.process(e, t, r, i, a, o, s, c, l, R);
		}
		d != null && a ? Xn(d, e && e.ref, o, t || e, !t) : d == null && e && e.ref != null && Xn(e.ref, null, o, e, !0);
	}, y = (e, t, n, r) => {
		if (e == null) o(t.el = u(t.children), n, r);
		else {
			let n = t.el = e.el;
			t.children !== e.children && f(n, t.children);
		}
	}, b = (e, t, n, r) => {
		e == null ? o(t.el = d(t.children || ""), n, r) : t.el = e.el;
	}, x = (e, t, n, r) => {
		[e.el, e.anchor] = _(e.children, t, n, r, e.el, e.anchor);
	}, S = ({ el: e, anchor: t }, n, r) => {
		let i;
		for (; e && e !== t;) i = h(e), o(e, n, r), e = i;
		o(t, n, r);
	}, C = ({ el: e, anchor: t }) => {
		let n;
		for (; e && e !== t;) n = h(e), s(e), e = n;
		s(t);
	}, w = (e, t, n, r, i, a, o, s, c) => {
		if (t.type === "svg" ? o = "svg" : t.type === "math" && (o = "mathml"), e == null) E(t, n, r, i, a, o, s, c);
		else {
			let n = e.el && e.el._isVueCE ? e.el : null;
			try {
				n && n._beginPatch(), O(e, t, i, a, o, s, c);
			} finally {
				n && n._endPatch();
			}
		}
	}, E = (e, t, n, r, i, a, s, u) => {
		let d, f, { props: m, shapeFlag: h, transition: g, dirs: _ } = e;
		if (d = e.el = l(e.type, a, m && m.is, m), h & 8 ? p(d, e.children) : h & 16 && D(e.children, d, null, r, i, Jr(e, a), s, u), _ && xn(e, null, r, "created"), ee(d, e, e.scopeId, s, r), m) {
			for (let e in m) e !== "value" && !T(e) && c(d, e, null, m[e], a, r);
			"value" in m && c(d, "value", null, m.value, a), (f = m.onVnodeBeforeMount) && Oi(f, r, e);
		}
		_ && xn(e, null, r, "beforeMount");
		let v = Xr(i, g);
		v && g.beforeEnter(d), o(d, t, n), ((f = m && m.onVnodeMounted) || v || _) && Gr(() => {
			try {
				f && Oi(f, r, e), v && g.enter(d), _ && xn(e, null, r, "mounted");
			} finally {}
		}, i);
	}, ee = (e, t, n, r, i) => {
		if (n && g(e, n), r) for (let t = 0; t < r.length; t++) g(e, r[t]);
		if (i) {
			let n = i.subTree;
			if (t === n || ni(n.type) && (n.ssContent === t || n.ssFallback === t)) {
				let t = i.vnode;
				ee(e, t, t.scopeId, t.slotScopeIds, i.parent);
			}
		}
	}, D = (e, t, n, r, i, a, o, s, c = 0) => {
		for (let l = c; l < e.length; l++) {
			let c = e[l] = s ? Ti(e[l]) : wi(e[l]);
			v(null, c, t, n, r, i, a, o, s);
		}
	}, O = (e, n, r, i, a, o, s) => {
		let l = n.el = e.el, { patchFlag: u, dynamicChildren: d, dirs: f } = n;
		u |= e.patchFlag & 16;
		let m = e.props || t, h = n.props || t, g;
		if (r && Yr(r, !1), (g = h.onVnodeBeforeUpdate) && Oi(g, r, n, e), f && xn(n, e, r, "beforeUpdate"), r && Yr(r, !0), d && (!e.dynamicChildren || e.dynamicChildren.length !== d.length) && (u = 0, s = !1, d = null), (m.innerHTML && h.innerHTML == null || m.textContent && h.textContent == null) && p(l, ""), d ? k(e.dynamicChildren, d, l, r, i, Jr(n, a), o) : s || oe(e, n, l, null, r, i, Jr(n, a), o, !1), u > 0) {
			if (u & 16) te(l, m, h, r, a);
			else if (u & 2 && m.class !== h.class && c(l, "class", null, h.class, a), u & 4 && c(l, "style", m.style, h.style, a), u & 8) {
				let e = n.dynamicProps;
				for (let t = 0; t < e.length; t++) {
					let n = e[t], i = m[n], o = h[n];
					(o !== i || n === "value") && c(l, n, i, o, a, r);
				}
			}
			u & 1 && e.children !== n.children && p(l, n.children);
		} else !s && d == null && te(l, m, h, r, a);
		((g = h.onVnodeUpdated) || f) && Gr(() => {
			g && Oi(g, r, n, e), f && xn(n, e, r, "updated");
		}, i);
	}, k = (e, t, n, r, i, a, o) => {
		for (let s = 0; s < t.length; s++) {
			let c = e[s], l = t[s], u = c.el && (c.type === J || !hi(c, l) || c.shapeFlag & 198) ? m(c.el) : n;
			v(c, l, u, null, r, i, a, o, !0);
		}
	}, te = (e, n, r, i, a) => {
		if (n !== r) {
			if (n !== t) for (let t in n) !T(t) && !(t in r) && c(e, t, n[t], null, a, i);
			for (let t in r) {
				if (T(t)) continue;
				let o = r[t], s = n[t];
				o !== s && t !== "value" && c(e, t, s, o, a, i);
			}
			"value" in r && c(e, "value", n.value, r.value, a);
		}
	}, A = (e, t, n, r, i, a, s, c, l) => {
		let d = t.el = e ? e.el : u(""), f = t.anchor = e ? e.anchor : u(""), { patchFlag: p, dynamicChildren: m, slotScopeIds: h } = t;
		h && (c = c ? c.concat(h) : h), e == null ? (o(d, n, r), o(f, n, r), D(t.children || [], n, f, i, a, s, c, l)) : p > 0 && p & 64 && m && e.dynamicChildren && e.dynamicChildren.length === m.length ? (k(e.dynamicChildren, m, n, i, a, s, c), (t.key != null || i && t === i.subTree) && Zr(e, t, !0)) : oe(e, t, n, f, i, a, s, c, l);
	}, j = (e, t, n, r, i, a, o, s, c) => {
		t.slotScopeIds = s, e == null ? t.shapeFlag & 512 ? i.ctx.activate(t, n, r, o, c) : M(t, n, r, i, a, o, c) : re(e, t, c);
	}, M = (e, t, n, r, i, a, o) => {
		let s = e.component = ji(e, r, i);
		if ($n(e) && (s.ctx.renderer = R), Bi(s, !1, o), s.asyncDep) {
			if (i && i.registerDep(s, N, o), !e.el) {
				let r = s.subTree = vi(ai);
				b(null, r, t, n), e.placeholder = r.el;
			}
		} else N(s, e, t, n, i, a, o);
	}, re = (e, t, n) => {
		let r = t.component = e.component;
		if (wr(e, t, n)) {
			if (r.asyncDep && !r.asyncResolved) {
				t.el = e.el, ae(r, t, n);
				return;
			}
			r.next = t, r.update();
		} else t.el = e.el, r.vnode = t;
	}, N = (e, t, n, r, i, a, o) => {
		let s = () => {
			if (e.isMounted) {
				let { next: t, bu: n, u: r, parent: s, vnode: c } = e;
				{
					let n = $r(e);
					if (n) {
						t && (t.el = c.el, ae(e, t, o)), n.asyncDep.then(() => {
							Gr(() => {
								e.isUnmounted || l();
							}, i);
						});
						return;
					}
				}
				let u = t, d;
				Yr(e, !1), t ? (t.el = c.el, ae(e, t, o)) : t = c, n && ne(n), (d = t.props && t.props.onVnodeBeforeUpdate) && Oi(d, s, t, c), Yr(e, !0);
				let f = xr(e), p = e.subTree;
				e.subTree = f, v(p, f, m(p.el), fe(p), e, i, a), t.el = f.el, u === null && Dr(e, f.el), r && Gr(r, i), (d = t.props && t.props.onVnodeUpdated) && Gr(() => Oi(d, s, t, c), i);
			} else {
				let o, { el: s, props: c } = t, { bm: l, m: u, parent: d, root: f, type: p } = e, m = Qn(t);
				if (Yr(e, !1), l && ne(l), !m && (o = c && c.onVnodeBeforeMount) && Oi(o, d, t), Yr(e, !0), s && z) {
					let t = () => {
						e.subTree = xr(e), z(s, e.subTree, e, i, null);
					};
					m && p.__asyncHydrate ? p.__asyncHydrate(s, e, t) : t();
				} else {
					f.ce && f.ce._hasShadowRoot() && f.ce._injectChildStyle(p, e.parent ? e.parent.type : void 0);
					let o = e.subTree = xr(e);
					v(null, o, n, r, e, i, a), t.el = o.el;
				}
				if (u && Gr(u, i), !m && (o = c && c.onVnodeMounted)) {
					let e = t;
					Gr(() => Oi(o, d, e), i);
				}
				(t.shapeFlag & 256 || d && Qn(d.vnode) && d.vnode.shapeFlag & 256) && e.a && Gr(e.a, i), e.isMounted = !0, t = n = r = null;
			}
		};
		e.scope.on();
		let c = e.effect = new be(s);
		e.scope.off();
		let l = e.update = c.run.bind(c), u = e.job = c.runIfDirty.bind(c);
		u.i = e, u.id = e.uid, c.scheduler = () => un(u), Yr(e, !0), l();
	}, ae = (e, t, n) => {
		t.component = e;
		let r = e.vnode.props;
		e.vnode = t, e.next = null, Mr(e, t.props, r, n), Wr(e, t.children, n), Ne(), pn(e), Pe();
	}, oe = (e, t, n, r, i, a, o, s, c = !1) => {
		let l = e && e.children, u = e ? e.shapeFlag : 0, d = t.children, { patchFlag: f, shapeFlag: m } = t;
		if (f > 0) {
			if (f & 128) {
				ce(l, d, n, r, i, a, o, s, c);
				return;
			}
			if (f & 256) {
				se(l, d, n, r, i, a, o, s, c);
				return;
			}
		}
		m & 8 ? (u & 16 && I(l, i, a), d !== l && p(n, d)) : u & 16 ? m & 16 ? ce(l, d, n, r, i, a, o, s, c) : I(l, i, a, !0) : (u & 8 && p(n, ""), m & 16 && D(d, n, r, i, a, o, s, c));
	}, se = (e, t, r, i, a, o, s, c, l) => {
		e ||= n, t ||= n;
		let u = e.length, d = t.length, f = Math.min(u, d), p = 0;
		for (; p < f; p++) {
			let n = t[p] = l ? Ti(t[p]) : wi(t[p]);
			v(e[p], n, r, null, a, o, s, c, l);
		}
		u > d ? I(e, a, o, !0, !1, f) : D(t, r, i, a, o, s, c, l, f);
	}, ce = (e, t, r, i, a, o, s, c, l) => {
		let u = 0, d = t.length, f = e.length - 1, p = d - 1;
		for (; u <= f && u <= p;) {
			let n = e[u], i = t[u] = l ? Ti(t[u]) : wi(t[u]);
			if (hi(n, i)) v(n, i, r, null, a, o, s, c, l);
			else break;
			u++;
		}
		for (; u <= f && u <= p;) {
			let n = e[f], i = t[p] = l ? Ti(t[p]) : wi(t[p]);
			if (hi(n, i)) v(n, i, r, null, a, o, s, c, l);
			else break;
			f--, p--;
		}
		if (u > f) {
			if (u <= p) {
				let e = p + 1, n = e < d ? t[e].el : i;
				for (; u <= p;) v(null, t[u] = l ? Ti(t[u]) : wi(t[u]), r, n, a, o, s, c, l), u++;
			}
		} else if (u > p) for (; u <= f;) le(e[u], a, o, !0), u++;
		else {
			let m = u, h = u, g = /* @__PURE__ */ new Map();
			for (u = h; u <= p; u++) {
				let e = t[u] = l ? Ti(t[u]) : wi(t[u]);
				e.key != null && g.set(e.key, u);
			}
			let _, y = 0, b = p - h + 1, x = !1, S = 0, C = Array(b);
			for (u = 0; u < b; u++) C[u] = 0;
			for (u = m; u <= f; u++) {
				let n = e[u];
				if (y >= b) {
					le(n, a, o, !0);
					continue;
				}
				let i;
				if (n.key != null) i = g.get(n.key);
				else for (_ = h; _ <= p; _++) if (C[_ - h] === 0 && hi(n, t[_])) {
					i = _;
					break;
				}
				i === void 0 ? le(n, a, o, !0) : (C[i - h] = u + 1, i >= S ? S = i : x = !0, v(n, t[i], r, null, a, o, s, c, l), y++);
			}
			let w = x ? Qr(C) : n;
			for (_ = w.length - 1, u = b - 1; u >= 0; u--) {
				let e = h + u, n = t[e], f = t[e + 1], p = e + 1 < d ? f.el || ti(f) : i;
				C[u] === 0 ? v(null, n, r, p, a, o, s, c, l) : x && (_ < 0 || u !== w[_] ? P(n, r, p, 2) : _--);
			}
		}
	}, P = (e, t, n, r, i = null) => {
		let { el: a, type: c, transition: l, children: u, shapeFlag: d } = e;
		if (d & 6) P(e.component.subTree, t, n, r);
		else if (d & 128) e.suspense.move(t, n, r);
		else if (d & 64) c.move(e, t, n, R);
		else if (c === J) {
			o(a, t, n);
			for (let e = 0; e < u.length; e++) P(u[e], t, n, r);
			o(e.anchor, t, n);
		} else if (c === oi) S(e, t, n);
		else if (r !== 2 && d & 1 && l) {
			if (r === 0) l.persisted && !a[Hn] ? o(a, t, n) : (l.beforeEnter(a), o(a, t, n), Gr(() => l.enter(a), i));
			else {
				let { leave: r, delayLeave: i, afterLeave: c } = l, u = () => {
					e.ctx.isUnmounted ? s(a) : o(a, t, n);
				}, d = () => {
					let e = a._isLeaving || !!a[Hn];
					a._isLeaving && a[Hn](!0), l.persisted && !e ? u() : r(a, () => {
						u(), c && c();
					});
				};
				i ? i(a, u, d) : d();
			}
		} else o(a, t, n);
	}, le = (e, t, n, r = !1, i = !1) => {
		let { type: a, props: o, ref: s, children: c, dynamicChildren: l, shapeFlag: u, patchFlag: d, dirs: f, cacheIndex: p, memo: m } = e;
		if ((d === -2 || l && l.hasOnce) && (i = !1), s != null && (Ne(), Xn(s, null, n, e, !0), Pe()), p == null || e.ctx && e.ctx !== t || (t.renderCache[p] = void 0), u & 256) {
			t.ctx.deactivate(e);
			return;
		}
		let h = u & 1 && f, g = !Qn(e), _;
		if (g && (_ = o && o.onVnodeBeforeUnmount) && Oi(_, t, e), u & 6) F(e.component, n, r);
		else {
			if (u & 128) {
				e.suspense.unmount(n, r);
				return;
			}
			h && xn(e, null, t, "beforeUnmount"), u & 64 ? e.type.remove(e, t, n, R, r) : l && !l.hasOnce && (a !== J || d > 0 && d & 64) ? I(l, t, n, !1, !0) : (a === J && d & 384 || !i && u & 16) && I(c, t, n), r && ue(e);
		}
		let v = m != null && p == null;
		(g && (_ = o && o.onVnodeUnmounted) || h || v) && Gr(() => {
			_ && Oi(_, t, e), h && xn(e, null, t, "unmounted"), v && (e.el = null);
		}, n);
	}, ue = (e) => {
		let { type: t, el: n, anchor: r, transition: i } = e;
		if (t === J) {
			de(n, r);
			return;
		}
		if (t === oi) {
			C(e), i && !i.persisted && i.afterLeave && i.afterLeave();
			return;
		}
		let a = () => {
			s(n), i && !i.persisted && i.afterLeave && i.afterLeave();
		};
		if (e.shapeFlag & 1 && i && !i.persisted) {
			let { leave: t, delayLeave: r } = i, o = () => t(n, a);
			r ? r(e.el, a, o) : o();
		} else a();
	}, de = (e, t) => {
		let n;
		for (; e !== t;) n = h(e), s(e), e = n;
		s(t);
	}, F = (e, t, n) => {
		let { bum: r, scope: i, job: a, subTree: o, um: s, m: c, a: l } = e;
		ei(c), ei(l), r && ne(r), i.stop(), a ? (a.flags |= 8, le(o, e, t, n)) : e.vnode.el && o && (o.transition = e.vnode.transition, le(o, e, t, n)), s && Gr(s, t), Gr(() => {
			e.isUnmounted = !0;
		}, t);
	}, I = (e, t, n, r = !1, i = !1, a = 0) => {
		for (let o = a; o < e.length; o++) le(e[o], t, n, r, i);
	}, fe = (e) => {
		if (e.shapeFlag & 6) return fe(e.component.subTree);
		if (e.shapeFlag & 128) return e.suspense.next();
		let t = h(e.anchor || e.el), n = t && t[kn];
		return n ? h(n) : t;
	}, pe = !1, L = (e, t, n) => {
		let r;
		e == null ? t._vnode && (le(t._vnode, null, null, !0), r = t._vnode.component) : v(t._vnode || null, e, t, null, null, null, n), t._vnode = e, pe ||= (pe = !0, pn(r), mn(), !1);
	}, R = {
		p: v,
		um: le,
		m: P,
		r: ue,
		mt: M,
		mc: D,
		pc: oe,
		pbc: k,
		n: fe,
		o: e
	}, me, z;
	return i && ([me, z] = i(R)), {
		render: L,
		hydrate: me,
		createApp: hr(L, me)
	};
}
function Jr({ type: e, props: t }, n) {
	return n === "svg" && e === "foreignObject" || n === "mathml" && e === "annotation-xml" && t && t.encoding && t.encoding.includes("html") ? void 0 : n;
}
function Yr({ effect: e, job: t }, n) {
	n ? (e.flags |= 32, t.flags |= 4) : (e.flags &= -33, t.flags &= -5);
}
function Xr(e, t) {
	return (!e || e && !e.pendingBranch) && t && !t.persisted;
}
function Zr(e, t, n = !1) {
	let r = e.children, i = t.children;
	if (d(r) && d(i)) for (let e = 0; e < r.length; e++) {
		let t = r[e], a = i[e];
		a.shapeFlag & 1 && !a.dynamicChildren && ((a.patchFlag <= 0 || a.patchFlag === 32) && (a = i[e] = Ti(i[e]), a.el = t.el), !n && a.patchFlag !== -2 && Zr(t, a)), a.type === ii && (a.patchFlag === -1 && (a = i[e] = Ti(a)), a.el = t.el), a.type === ai && !a.el && (a.el = t.el);
	}
}
function Qr(e) {
	let t = e.slice(), n = [0], r, i, a, o, s, c = e.length;
	for (r = 0; r < c; r++) {
		let c = e[r];
		if (c !== 0) {
			if (i = n[n.length - 1], e[i] < c) {
				t[r] = i, n.push(r);
				continue;
			}
			for (a = 0, o = n.length - 1; a < o;) s = a + o >> 1, e[n[s]] < c ? a = s + 1 : o = s;
			c < e[n[a]] && (a > 0 && (t[r] = n[a - 1]), n[a] = r);
		}
	}
	for (a = n.length, o = n[a - 1]; a-- > 0;) n[a] = o, o = t[o];
	return n;
}
function $r(e) {
	let t = e.subTree.component;
	if (t) return t.asyncDep && !t.asyncResolved ? t : $r(t);
}
function ei(e) {
	if (e) for (let t = 0; t < e.length; t++) e[t].flags |= 8;
}
function ti(e) {
	if (e.placeholder) return e.placeholder;
	let t = e.component;
	return t ? ti(t.subTree) : null;
}
var ni = (e) => e.__isSuspense;
function ri(e, t) {
	t && t.pendingBranch ? d(e) ? t.effects.push(...e) : t.effects.push(e) : fn(e);
}
var J = /* @__PURE__ */ Symbol.for("v-fgt"), ii = /* @__PURE__ */ Symbol.for("v-txt"), ai = /* @__PURE__ */ Symbol.for("v-cmt"), oi = /* @__PURE__ */ Symbol.for("v-stc"), si = [], ci = null;
function Y(e = !1) {
	si.push(ci = e ? null : []);
}
function li() {
	si.pop(), ci = si[si.length - 1] || null;
}
var ui = 1;
function di(e, t = !1) {
	ui += e, e < 0 && ci && t && (ci.hasOnce = !0);
}
function fi(e) {
	return e.dynamicChildren = ui > 0 ? ci || n : null, li(), ui > 0 && ci && ci.push(e), e;
}
function X(e, t, n, r, i, a) {
	return fi(Z(e, t, n, r, i, a, !0));
}
function pi(e, t, n, r, i) {
	return fi(vi(e, t, n, r, i, !0));
}
function mi(e) {
	return e ? e.__v_isVNode === !0 : !1;
}
function hi(e, t) {
	return e.type === t.type && e.key === t.key;
}
var gi = ({ key: e }) => e ?? null, _i = ({ ref: e, ref_key: t, ref_for: n }) => (typeof e == "number" && (e = "" + e), e == null ? null : g(e) || /* @__PURE__ */ It(e) || h(e) ? {
	i: _n,
	r: e,
	k: t,
	f: !!n
} : e);
function Z(e, t = null, n = null, r = 0, i = null, a = e === J ? 0 : 1, o = !1, s = !1) {
	let c = {
		__v_isVNode: !0,
		__v_skip: !0,
		type: e,
		props: t,
		key: t && gi(t),
		ref: t && _i(t),
		scopeId: vn,
		slotScopeIds: null,
		children: n,
		component: null,
		suspense: null,
		ssContent: null,
		ssFallback: null,
		dirs: null,
		transition: null,
		el: null,
		anchor: null,
		target: null,
		targetStart: null,
		targetAnchor: null,
		staticCount: 0,
		shapeFlag: a,
		patchFlag: r,
		dynamicProps: i,
		dynamicChildren: null,
		appContext: null,
		ctx: _n
	};
	return s ? (Ei(c, n), a & 128 && e.normalize(c)) : n && (c.shapeFlag |= g(n) ? 8 : 16), ui > 0 && !o && ci && (c.patchFlag > 0 || a & 6) && c.patchFlag !== 32 && ci.push(c), c;
}
var vi = yi;
function yi(e, t = null, n = null, r = 0, i = null, a = !1) {
	if (e && e !== ar || (e = ai), mi(e)) {
		let r = xi(e, t, !0);
		return n && Ei(r, n), ui > 0 && !a && ci && (r.shapeFlag & 6 ? ci[ci.indexOf(e)] = r : ci.push(r)), r.patchFlag = -2, r;
	}
	if (Ji(e) && (e = e.__vccOpts), t) {
		t = bi(t);
		let { class: e, style: n } = t;
		e && !g(e) && (t.class = le(e)), v(n) && (/* @__PURE__ */ jt(n) && !d(n) && (n = s({}, n)), t.style = ae(n));
	}
	let o = g(e) ? 1 : ni(e) ? 128 : An(e) ? 64 : v(e) ? 4 : h(e) ? 2 : 0;
	return Z(e, t, n, r, i, o, a, !0);
}
function bi(e) {
	return e ? /* @__PURE__ */ jt(e) || Ar(e) ? s({}, e) : e : null;
}
function xi(e, t, n = !1, r = !1) {
	let { props: i, ref: a, patchFlag: o, children: s, transition: c } = e, l = t ? Di(i || {}, t) : i, u = {
		__v_isVNode: !0,
		__v_skip: !0,
		type: e.type,
		props: l,
		key: l && gi(l),
		ref: t && t.ref ? n && a ? d(a) ? a.concat(_i(t)) : [a, _i(t)] : _i(t) : a,
		scopeId: e.scopeId,
		slotScopeIds: e.slotScopeIds,
		children: s,
		target: e.target,
		targetStart: e.targetStart,
		targetAnchor: e.targetAnchor,
		staticCount: e.staticCount,
		shapeFlag: e.shapeFlag,
		patchFlag: t && e.type !== J ? o === -1 ? 16 : o | 16 : o,
		dynamicProps: e.dynamicProps,
		dynamicChildren: e.dynamicChildren,
		appContext: e.appContext,
		dirs: e.dirs,
		transition: c,
		component: e.component,
		suspense: e.suspense,
		ssContent: e.ssContent && xi(e.ssContent),
		ssFallback: e.ssFallback && xi(e.ssFallback),
		placeholder: e.placeholder,
		el: e.el,
		anchor: e.anchor,
		ctx: e.ctx,
		ce: e.ce,
		cacheIndex: e.cacheIndex
	};
	return c && r && Gn(u, c.clone(u)), u;
}
function Si(e = " ", t = 0) {
	return vi(ii, null, e, t);
}
function Ci(e, t) {
	let n = vi(oi, null, e);
	return n.staticCount = t, n;
}
function Q(e = "", t = !1) {
	return t ? (Y(), pi(ai, null, e)) : vi(ai, null, e);
}
function wi(e) {
	return e == null || typeof e == "boolean" ? vi(ai) : d(e) ? vi(J, null, e.slice()) : mi(e) ? Ti(e) : vi(ii, null, String(e));
}
function Ti(e) {
	return e.el === null && e.patchFlag !== -1 || e.memo ? e : xi(e);
}
function Ei(e, t) {
	let n = 0, { shapeFlag: r } = e;
	if (t == null) t = null;
	else if (d(t)) n = 16;
	else if (typeof t == "object") {
		if (r & 65) {
			let n = t.default;
			n && (n._c && (n._d = !1), Ei(e, n()), n._c && (n._d = !0));
			return;
		}
		{
			n = 32;
			let r = t._;
			!r && !Ar(t) ? t._ctx = _n : r === 3 && _n && (_n.slots._ === 1 ? t._ = 1 : (t._ = 2, e.patchFlag |= 1024));
		}
	} else if (h(t)) {
		if (r & 65) {
			Ei(e, { default: t });
			return;
		}
		t = {
			default: t,
			_ctx: _n
		}, n = 32;
	} else t = String(t), r & 64 ? (n = 16, t = [Si(t)]) : n = 8;
	e.children = t, e.shapeFlag |= n;
}
function Di(...e) {
	let t = {};
	for (let n = 0; n < e.length; n++) {
		let r = e[n];
		for (let e in r) if (e === "class") t.class !== r.class && (t.class = le([t.class, r.class]));
		else if (e === "style") t.style = ae([t.style, r.style]);
		else if (a(e)) {
			let n = t[e], i = r[e];
			i && n !== i && !(d(n) && n.includes(i)) ? t[e] = n ? [].concat(n, i) : i : i == null && n == null && !o(e) && (t[e] = i);
		} else e !== "" && (t[e] = r[e]);
	}
	return t;
}
function Oi(e, t, n, r = null) {
	Zt(e, t, 7, [n, r]);
}
var ki = pr(), Ai = 0;
function ji(e, n, r) {
	let i = e.type, a = (n ? n.appContext : e.appContext) || ki, o = {
		uid: Ai++,
		vnode: e,
		type: i,
		parent: n,
		appContext: a,
		root: null,
		next: null,
		subTree: null,
		effect: null,
		update: null,
		job: null,
		scope: new _e(!0),
		render: null,
		proxy: null,
		exposed: null,
		exposeProxy: null,
		withProxy: null,
		provides: n ? n.provides : Object.create(a.provides),
		ids: n ? n.ids : [
			"",
			0,
			0
		],
		accessCache: null,
		renderCache: [],
		components: null,
		directives: null,
		propsOptions: Fr(i, a),
		emitsOptions: yr(i, a),
		emit: null,
		emitted: null,
		propsDefaults: t,
		inheritAttrs: i.inheritAttrs,
		ctx: t,
		data: t,
		props: t,
		attrs: t,
		slots: t,
		refs: t,
		setupState: t,
		setupContext: null,
		suspense: r,
		suspenseId: r ? r.pendingId : 0,
		asyncDep: null,
		asyncResolved: !1,
		isMounted: !1,
		isUnmounted: !1,
		isDeactivated: !1,
		bc: null,
		c: null,
		bm: null,
		m: null,
		bu: null,
		u: null,
		um: null,
		bum: null,
		da: null,
		a: null,
		rtg: null,
		rtc: null,
		ec: null,
		sp: null
	};
	return o.ctx = { _: o }, o.root = n ? n.root : o, o.emit = vr.bind(null, o), e.ce && e.ce(o), o;
}
var Mi = null, Ni = () => Mi || _n, Pi, Fi;
{
	let e = ie(), t = (t, n) => {
		let r;
		return (r = e[t]) || (r = e[t] = []), r.push(n), (e) => {
			r.length > 1 ? r.forEach((t) => t(e)) : r[0](e);
		};
	};
	Pi = t("__VUE_INSTANCE_SETTERS__", (e) => Mi = e), Fi = t("__VUE_SSR_SETTERS__", (e) => zi = e);
}
var Ii = (e) => {
	let t = Mi;
	return Pi(e), e.scope.on(), () => {
		e.scope.off(), Pi(t);
	};
}, Li = () => {
	Mi && Mi.scope.off(), Pi(null);
};
function Ri(e) {
	return e.vnode.shapeFlag & 4;
}
var zi = !1;
function Bi(e, t = !1, n = !1) {
	t && Fi(t);
	let { props: r, children: i } = e.vnode, a = Ri(e);
	jr(e, r, a, t), Ur(e, i, n || t);
	let o = a ? Vi(e, t) : void 0;
	return t && Fi(!1), o;
}
function Vi(e, t) {
	let n = e.type;
	e.accessCache = /* @__PURE__ */ Object.create(null), e.proxy = new Proxy(e.ctx, fr);
	let { setup: r } = n;
	if (r) {
		Ne();
		let n = e.setupContext = r.length > 1 ? Gi(e) : null, i = Ii(e), a = Xt(r, e, 0, [e.props, n]), o = y(a);
		if (Pe(), i(), (o || e.sp) && !Qn(e) && qn(e), o) {
			if (a.then(Li, Li), t) return a.then((n) => {
				Fi(!0);
				try {
					Hi(e, n, t);
				} finally {
					Fi(!1);
				}
			}).catch((t) => {
				Qt(t, e, 0);
			});
			e.asyncDep = a;
		} else Hi(e, a, t);
	} else Ui(e, t);
}
function Hi(e, t, n) {
	h(t) ? e.type.__ssrInlineRender ? e.ssrRender = t : e.render = t : v(t) && (e.setupState = Vt(t)), Ui(e, n);
}
function Ui(e, t, n) {
	let i = e.type;
	e.render ||= i.render || r;
}
var Wi = { get(e, t) {
	return Ue(e, "get", ""), e[t];
} };
function Gi(e) {
	return {
		attrs: new Proxy(e.attrs, Wi),
		slots: e.slots,
		emit: e.emit,
		expose: (t) => {
			e.exposed = t || {};
		}
	};
}
function Ki(e) {
	return e.exposed ? e.exposeProxy ||= new Proxy(Vt(Nt(e.exposed)), {
		get(t, n) {
			if (n in t) return t[n];
			if (n in ur) return ur[n](e);
		},
		has(e, t) {
			return t in e || t in ur;
		}
	}) : e.proxy;
}
function qi(e, t = !0) {
	return h(e) ? e.displayName || e.name : e.name || t && e.__name;
}
function Ji(e) {
	return h(e) && "__vccOpts" in e;
}
var $ = (e, t) => /* @__PURE__ */ Ut(e, t, zi), Yi = "3.5.43", Xi = void 0, Zi = typeof window < "u" && window.trustedTypes;
if (Zi) try {
	Xi = /* @__PURE__ */ Zi.createPolicy("vue", { createHTML: (e) => e });
} catch {}
var Qi = Xi ? (e) => Xi.createHTML(e) : (e) => e, $i = "http://www.w3.org/2000/svg", ea = "http://www.w3.org/1998/Math/MathML", ta = typeof document < "u" ? document : null, na = ta && /* @__PURE__ */ ta.createElement("template"), ra = {
	insert: (e, t, n) => {
		t.insertBefore(e, n || null);
	},
	remove: (e) => {
		let t = e.parentNode;
		t && t.removeChild(e);
	},
	createElement: (e, t, n, r) => {
		let i = t === "svg" ? ta.createElementNS($i, e) : t === "mathml" ? ta.createElementNS(ea, e) : n ? ta.createElement(e, { is: n }) : ta.createElement(e);
		return e === "select" && r && r.multiple != null && i.setAttribute("multiple", r.multiple), i;
	},
	createText: (e) => ta.createTextNode(e),
	createComment: (e) => ta.createComment(e),
	setText: (e, t) => {
		e.nodeValue = t;
	},
	setElementText: (e, t) => {
		e.textContent = t;
	},
	parentNode: (e) => e.parentNode,
	nextSibling: (e) => e.nextSibling,
	querySelector: (e) => ta.querySelector(e),
	setScopeId(e, t) {
		e.setAttribute(t, "");
	},
	insertStaticContent(e, t, n, r, i, a) {
		let o = n ? n.previousSibling : t.lastChild;
		if (i && (i === a || i.nextSibling)) for (; t.insertBefore(i.cloneNode(!0), n), i !== a && (i = i.nextSibling););
		else {
			na.innerHTML = Qi(r === "svg" ? `<svg>${e}</svg>` : r === "mathml" ? `<math>${e}</math>` : e);
			let i = na.content;
			if (r === "svg" || r === "mathml") {
				let e = i.firstChild;
				for (; e.firstChild;) i.appendChild(e.firstChild);
				i.removeChild(e);
			}
			t.insertBefore(i, n);
		}
		return [o ? o.nextSibling : t.firstChild, n ? n.previousSibling : t.lastChild];
	}
}, ia = /* @__PURE__ */ Symbol("_vtc");
function aa(e, t, n) {
	let r = e[ia];
	r && (t = (t ? [t, ...r] : [...r]).join(" ")), t == null ? e.removeAttribute("class") : n ? e.setAttribute("class", t) : e.className = t;
}
var oa = /* @__PURE__ */ Symbol("_vod"), sa = /* @__PURE__ */ Symbol("_vsh"), ca = /* @__PURE__ */ Symbol(""), la = /(?:^|;)\s*display\s*:/;
function ua(e, t, n) {
	let r = e.style, i = g(n), a = !1;
	if (n && !i) {
		if (t) {
			if (g(t)) for (let e of t.split(";")) {
				let t = e.slice(0, e.indexOf(":")).trim();
				n[t] ?? fa(r, t, "");
			}
			else for (let e in t) n[e] ?? fa(r, e, "");
		}
		for (let i in n) {
			i === "display" && (a = !0);
			let o = n[i];
			o == null ? fa(r, i, "") : ga(e, i, !g(t) && t ? t[i] : void 0, o) || fa(r, i, o);
		}
	} else if (i) {
		if (t !== n) {
			let e = r[ca];
			e && (n += ";" + e), r.cssText = n, a = la.test(n);
		}
	} else t && e.removeAttribute("style");
	oa in e && (e[oa] = a ? r.display : "", e[sa] && (r.display = "none"));
}
var da = /\s*!important$/;
function fa(e, t, n) {
	if (d(n)) n.forEach((n) => fa(e, t, n));
	else if (n ??= "", t.startsWith("--")) da.test(n) ? e.setProperty(t, n.replace(da, ""), "important") : e.setProperty(t, n);
	else {
		let r = ha(e, t);
		da.test(n) ? e.setProperty(k(r), n.replace(da, ""), "important") : e[r] = n;
	}
}
var pa = [
	"Webkit",
	"Moz",
	"ms"
], ma = {};
function ha(e, t) {
	let n = ma[t];
	if (n) return n;
	let r = D(t);
	if (r !== "filter" && r in e) return ma[t] = r;
	r = te(r);
	for (let n = 0; n < pa.length; n++) {
		let i = pa[n] + r;
		if (i in e) return ma[t] = i;
	}
	return t;
}
function ga(e, t, n, r) {
	return e.tagName === "TEXTAREA" && (t === "width" || t === "height") && g(r) && n === r;
}
var _a = "http://www.w3.org/1999/xlink";
function va(e, t, n, r, i, a = ue(t)) {
	r && t.startsWith("xlink:") ? n == null ? e.removeAttributeNS(_a, t.slice(6, t.length)) : e.setAttributeNS(_a, t, n) : n == null || a && !de(n) ? e.removeAttribute(t) : e.setAttribute(t, a ? "" : _(n) ? String(n) : n);
}
function ya(e, t, n, r, i) {
	if (t === "innerHTML" || t === "textContent") {
		n != null && (e[t] = t === "innerHTML" ? Qi(n) : n);
		return;
	}
	let a = e.tagName;
	if (t === "value" && a !== "PROGRESS" && !a.includes("-")) {
		let r = a === "OPTION" ? e.getAttribute("value") || "" : e.value, i = n == null ? e.type === "checkbox" ? "on" : "" : String(n);
		r === i && "_value" in e || (e.value = i), n ?? e.removeAttribute(t), e._value = n;
		return;
	}
	let o = !1;
	if (n === "" || n == null) {
		let r = typeof e[t];
		r === "boolean" ? n = de(n) : n == null && r === "string" ? (n = "", o = !0) : r === "number" && (n = 0, o = !0);
	}
	try {
		e[t] = n;
	} catch {}
	o && e.removeAttribute(i || t);
}
function ba(e, t, n, r) {
	e.addEventListener(t, n, r);
}
function xa(e, t, n, r) {
	e.removeEventListener(t, n, r);
}
var Sa = /* @__PURE__ */ Symbol("_vei");
function Ca(e, t, n, r, i = null) {
	let a = e[Sa] || (e[Sa] = {}), o = a[t];
	if (r && o) o.value = r;
	else {
		let [n, s] = Ea(t);
		r ? ba(e, n, a[t] = Aa(r, i), s) : o && (xa(e, n, o, s), a[t] = void 0);
	}
}
var wa = /(Once|Passive|Capture)$/, Ta = /^on:?(?:Once|Passive|Capture)$/;
function Ea(e) {
	let t, n;
	for (; (n = e.match(wa)) && !Ta.test(e);) t ||= {}, e = e.slice(0, e.length - n[1].length), t[n[1].toLowerCase()] = !0;
	return [e[2] === ":" ? e.slice(3) : k(e.slice(2)), t];
}
var Da = 0, Oa = /* @__PURE__ */ Promise.resolve(), ka = () => Da ||= (Oa.then(() => Da = 0), Date.now());
function Aa(e, t) {
	let n = (e) => {
		if (!e._vts) e._vts = Date.now();
		else if (e._vts <= n.attached) return;
		let r = n.value;
		if (d(r)) {
			let n = e.stopImmediatePropagation;
			e.stopImmediatePropagation = () => {
				n.call(e), e._stopped = !0;
			};
			let i = r.slice(), a = [e];
			for (let n = 0; n < i.length && !e._stopped; n++) {
				let e = i[n];
				e && Zt(e, t, 5, a);
			}
		} else Zt(r, t, 5, [e]);
	};
	return n.value = e, n.attached = ka(), n;
}
var ja = (e) => e.charCodeAt(0) === 111 && e.charCodeAt(1) === 110 && e.charCodeAt(2) > 96 && e.charCodeAt(2) < 123, Ma = (e, t, n, r, i, s) => {
	let c = i === "svg";
	t === "class" ? aa(e, r, c) : t === "style" ? ua(e, n, r) : a(t) ? o(t) || Ca(e, t, n, r, s) : (t[0] === "." ? (t = t.slice(1), 1) : t[0] === "^" ? (t = t.slice(1), 0) : Na(e, t, r, c)) ? (ya(e, t, r), e.tagName.includes("-") || t !== "value" && t !== "checked" && t !== "selected" || va(e, t, r, c, s, t !== "value")) : e._isVueCE && (Pa(e, t) || e._def.__asyncLoader && (/[A-Z]/.test(t) || !g(r))) ? ya(e, D(t), r, s, t) : (t === "true-value" ? e._trueValue = r : t === "false-value" && (e._falseValue = r), va(e, t, r, c));
};
function Na(e, t, n, r) {
	if (r) return !!(t === "innerHTML" || t === "textContent" || t in e && ja(t) && h(n));
	if (t === "spellcheck" || t === "draggable" || t === "translate" || t === "autocorrect" || t === "sandbox" && e.tagName === "IFRAME" || t === "form" || t === "list" && e.tagName === "INPUT" || t === "type" && e.tagName === "TEXTAREA") return !1;
	if (t === "width" || t === "height") {
		let t = e.tagName;
		if (t === "IMG" || t === "VIDEO" || t === "CANVAS" || t === "SOURCE") return !1;
	}
	return ja(t) && g(n) ? !1 : t in e;
}
function Pa(e, t) {
	let n = e._def.props;
	if (!n) return !1;
	let r = D(t);
	return Array.isArray(n) ? n.some((e) => D(e) === r) : Object.keys(n).some((e) => D(e) === r);
}
var Fa = (e) => {
	let t = e.props["onUpdate:modelValue"] || !1;
	return d(t) ? (e) => ne(t, e) : t;
};
function Ia(e) {
	e.target.composing = !0;
}
function La(e) {
	let t = e.target;
	t.composing && (t.composing = !1, t.dispatchEvent(new Event("input")));
}
var Ra = /* @__PURE__ */ Symbol("_assign"), za = /* @__PURE__ */ Symbol("_initialValue");
function Ba(e, t, n) {
	return t && (e = e.trim()), n && (e = re(e)), e;
}
var Va = {
	created(e, { modifiers: { lazy: t, trim: n, number: r } }, i) {
		e.parentNode && (e.type === "text" ? e[za] = e.defaultValue.replace(/[\r\n]/g, "") : e.type === "textarea" && (e[za] = e.defaultValue.replace(/\r\n?/g, "\n"))), e[Ra] = Fa(i);
		let a = r || i.props && i.props.type === "number";
		ba(e, t ? "change" : "input", (t) => {
			t.target.composing || e[Ra](Ba(e.value, n, a));
		}), (n || a) && ba(e, "change", () => {
			e.value = Ba(e.value, n, a);
		}), t || (ba(e, "compositionstart", Ia), ba(e, "compositionend", La), ba(e, "change", La));
	},
	mounted(e, { value: t, modifiers: { trim: n, number: r } }) {
		let i = t ?? "", a = e[za];
		delete e[za], a !== void 0 && (e.type === "text" || e.type === "textarea") && e.value !== a ? e[Ra](Ba(e.value, n, r)) : e.value = i;
	},
	beforeUpdate(e, { value: t, oldValue: n, modifiers: { lazy: r, trim: i, number: a } }, o) {
		if (e[Ra] = Fa(o), e.composing) return;
		let s = (a || e.type === "number") && !/^0\d/.test(e.value) ? re(e.value) : e.value, c = t ?? "";
		if (s === c) return;
		let l = e.getRootNode();
		(l instanceof Document || l instanceof ShadowRoot) && l.activeElement === e && e.type !== "range" && (r && t === n || i && e.value.trim() === c) || (e.value = c);
	}
}, Ha = {
	deep: !0,
	created(e, t, n) {
		e[Ra] = Fa(n), ba(e, "change", () => {
			let t = e._modelValue, n = qa(e), r = e.checked, i = e[Ra];
			if (d(t)) {
				let e = R(t, n), a = e !== -1;
				if (r && !a) i(t.concat(n));
				else if (!r && a) {
					let n = [...t];
					n.splice(e, 1), i(n);
				}
			} else if (p(t)) {
				let e = new Set(t);
				r ? e.add(n) : e.delete(n), i(e);
			} else i(Ja(e, r));
		});
	},
	mounted: Ua,
	beforeUpdate(e, t, n) {
		e[Ra] = Fa(n), Ua(e, t, n);
	}
};
function Ua(e, { value: t, oldValue: n }, r) {
	e._modelValue = t;
	let i;
	if (d(t)) i = R(t, r.props.value) > -1;
	else if (p(t)) i = t.has(r.props.value);
	else {
		if (t === n) return;
		i = L(t, Ja(e, !0));
	}
	e.checked !== i && (e.checked = i);
}
var Wa = {
	deep: !0,
	created(e, { value: t, modifiers: { number: n } }, r) {
		e._modelValue = t, ba(e, "change", () => {
			let t = Array.prototype.filter.call(e.options, (e) => e.selected).map((e) => n ? re(qa(e)) : qa(e)), r = e.multiple, i = r ? p(e._modelValue) ? new Set(t) : t : t[0], a = e._pendingValue = [r, r ? d(i) ? t.slice() : t : i];
			try {
				e[Ra](i);
			} finally {
				cn(() => {
					e._pendingValue === a && (e._pendingValue = void 0);
				});
			}
		}), e[Ra] = Fa(r);
	},
	mounted(e, { value: t }) {
		Ka(e, t);
	},
	beforeUpdate(e, { value: t }, n) {
		e._modelValue = t, e[Ra] = Fa(n);
	},
	updated(e, { value: t }) {
		let n = e._pendingValue;
		e._pendingValue = void 0, n && n[0] === e.multiple && Ga(t, n[1], n[0]) || Ka(e, t);
	}
};
function Ga(e, t, n) {
	if (!n || d(e)) return L(e, t);
	if (p(e)) {
		if (e.size !== t.length) return !1;
		for (let n of t) if (!e.has(n)) return !1;
		return !0;
	}
	return !1;
}
function Ka(e, t) {
	let n = e.multiple, r = d(t);
	if (!n || r || p(t)) {
		for (let i = 0, a = e.options.length; i < a; i++) {
			let a = e.options[i], o = qa(a);
			if (n) {
				if (r) {
					let e = typeof o;
					a.selected = e === "string" || e === "number" ? t.some((e) => String(e) === String(o)) : R(t, o) > -1;
				} else a.selected = t.has(o);
			} else if (L(qa(a), t)) {
				e.selectedIndex !== i && (e.selectedIndex = i);
				return;
			}
		}
		!n && e.selectedIndex !== -1 && (e.selectedIndex = -1);
	}
}
function qa(e) {
	return "_value" in e ? e._value : e.value;
}
function Ja(e, t) {
	let n = t ? "_trueValue" : "_falseValue";
	return n in e ? e[n] : t;
}
var Ya = [
	"ctrl",
	"shift",
	"alt",
	"meta"
], Xa = {
	stop: (e) => e.stopPropagation(),
	prevent: (e) => e.preventDefault(),
	self: (e) => e.target !== e.currentTarget,
	ctrl: (e) => !e.ctrlKey,
	shift: (e) => !e.shiftKey,
	alt: (e) => !e.altKey,
	meta: (e) => !e.metaKey,
	left: (e) => "button" in e && e.button !== 0,
	middle: (e) => "button" in e && e.button !== 1,
	right: (e) => "button" in e && e.button !== 2,
	exact: (e, t) => Ya.some((n) => e[`${n}Key`] && !t.includes(n))
}, Za = (e, t) => {
	if (!e) return e;
	let n = e._withMods ||= {}, r = t.join(".");
	return n[r] || (n[r] = ((n, ...r) => {
		for (let e = 0; e < t.length; e++) {
			let r = Xa[t[e]];
			if (r && r(n, t)) return;
		}
		return e(n, ...r);
	}));
}, Qa = {
	esc: "escape",
	space: " ",
	up: "arrow-up",
	left: "arrow-left",
	right: "arrow-right",
	down: "arrow-down",
	delete: "backspace"
}, $a = (e, t) => {
	let n = e._withKeys ||= {}, r = t.join(".");
	return n[r] || (n[r] = ((n) => {
		if (!("key" in n)) return;
		let r = k(n.key);
		if (t.some((e) => e === r || Qa[e] === r)) return e(n);
	}));
}, eo = /* @__PURE__ */ s({ patchProp: Ma }, ra), to;
function no() {
	return to ||= Kr(eo);
}
var ro = ((...e) => {
	let t = no().createApp(...e), { mount: n } = t;
	return t.mount = (e) => {
		let r = ao(e);
		if (!r) return;
		let i = t._component;
		h(i) || i.render || i.template || (i.template = r.innerHTML), r.nodeType === 1 && (r.textContent = "");
		let a = n(r, !1, io(r));
		return r instanceof Element && (r.removeAttribute("v-cloak"), r.setAttribute("data-v-app", "")), a;
	}, t;
});
function io(e) {
	if (e instanceof SVGElement) return "svg";
	if (typeof MathMLElement == "function" && e instanceof MathMLElement) return "mathml";
}
function ao(e) {
	return g(e) ? document.querySelector(e) : e;
}
// src/AuthShell.vue?vue&type=script&setup=true&lang.ts
var oo = ["hidden"], so = {
	class: "setup-card",
	"aria-labelledby": "setup-form-title"
}, co = ["disabled"], lo = ["hidden", "disabled"], uo = ["hidden"], fo = {
	class: "login-card",
	"aria-labelledby": "sign-in-title"
}, po = ["disabled"], mo = /* @__PURE__ */ Kn({
	__name: "AuthShell",
	setup(e) {
		let t = /* @__PURE__ */ G(!1), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G(null), o = /* @__PURE__ */ G(null), s = /* @__PURE__ */ G(null), c = /* @__PURE__ */ G(null), l = /* @__PURE__ */ G(null), u = /* @__PURE__ */ G(null), d = /* @__PURE__ */ G(null), f = /* @__PURE__ */ G(null), p = /* @__PURE__ */ G(null), m = /* @__PURE__ */ G(null), h = /* @__PURE__ */ G("loading");
		function g() {
			window.gfsAuthAPI.logout();
		}
		function _(e) {
			let t = e.detail?.view;
			if (!t || ![
				"setup",
				"login",
				"app",
				"public"
			].includes(t)) return;
			h.value = t;
			let n = document.getElementById("setup-loading"), r = document.getElementById("app-view");
			n && (n.hidden = !0), p.value && (p.value.hidden = t !== "setup"), m.value && (m.value.hidden = t !== "login"), r && (r.hidden = t !== "app"), f.value && (f.value.value = "");
		}
		nr(() => {
			window.addEventListener("gfs:auth-view", _);
		}), rr(() => {
			window.removeEventListener("gfs:auth-view", _);
		});
		function v() {
			for (let e of [
				s,
				c,
				l,
				u
			]) e.value && (e.value.value = "");
		}
		async function y() {
			if (!r.value) {
				r.value = !0;
				try {
					let e = await window.gfsAuthAPI.setupStatus();
					e?.installed === !0 && typeof e.setup_available == "boolean" ? (v(), window.gfsAuthAPI.showLogin("setup.complete", "success")) : window.gfsAuthAPI.status("setup", "setup.uncertain", "error");
				} catch {
					window.gfsAuthAPI.status("setup", "setup.uncertain", "error");
				} finally {
					r.value = !1;
				}
			}
		}
		async function b() {
			if (!(t.value || n.value)) {
				if (c.value.value !== l.value.value) window.gfsAuthAPI.status("setup", "setup.passwordMismatch", "error"), l.value?.focus();
				else if (!/^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(u.value.value)) window.gfsAuthAPI.status("setup", "setup.invalidToken", "error"), u.value?.focus();
				else {
					t.value = !0, await cn(), a.value && (a.value.textContent = window.gfsAuthAPI.translate("setup.creatingButton")), window.gfsAuthAPI.status("setup", "setup.initializing");
					try {
						await window.gfsAuthAPI.bootstrap(s.value.value, c.value.value, u.value.value), v(), window.gfsAuthAPI.showLogin("setup.complete", "success");
					} catch (e) {
						window.gfsAuthAPI.conflict(e) ? (v(), window.gfsAuthAPI.showLogin("setup.alreadyComplete", "error")) : (window.gfsAuthAPI.error("setup", e), window.gfsAuthAPI.uncertain(e) && (n.value = !0, window.gfsAuthAPI.status("setup", "setup.uncertain", "error"), await cn(), await y()));
					} finally {
						for (let e of [
							c,
							l,
							u
						]) e.value && (e.value.value = "");
						t.value = !1, await cn(), a.value && (a.value.textContent = window.gfsAuthAPI.translate("setup.createButton"));
					}
				}
			}
		}
		async function x() {
			if (!i.value) {
				i.value = !0, await cn(), o.value && (o.value.textContent = window.gfsAuthAPI.translate("login.signingInButton")), window.gfsAuthAPI.status("login", "login.starting");
				try {
					await window.gfsAuthAPI.login(d.value.value, f.value.value);
				} catch (e) {
					window.gfsAuthAPI.error("login", e);
				} finally {
					f.value && (f.value.value = ""), i.value = !1, await cn(), o.value && (o.value.textContent = window.gfsAuthAPI.translate("login.button"));
				}
			}
		}
		return (e, _) => (Y(), X(J, null, [
			(Y(), pi(zn, { to: ".account-block" }, [Z("button", {
				id: "logout-button",
				class: "button button-quiet",
				type: "button",
				"data-i18n": "account.logout",
				onClick: g
			}, "退出登录")])),
			Z("main", {
				id: "setup-view",
				ref_key: "setupView",
				ref: p,
				class: "setup-shell",
				hidden: h.value !== "setup"
			}, [_[7] ||= Ci("<section class=\"setup-aside\" aria-labelledby=\"setup-title\"><div class=\"brand-lockup\"><span class=\"brand-mark\" aria-hidden=\"true\">GFS</span><span class=\"brand-name\" data-i18n=\"brand.name\">文件中转台</span></div><div class=\"setup-statement\"><p class=\"eyebrow\" data-i18n=\"setup.eyebrow\">一次性初始化</p><h1 id=\"setup-title\"><span data-i18n=\"setup.titleLine1\">创建首个</span><br><span data-i18n=\"setup.titleLine2\">管理空间</span></h1><p data-i18n=\"setup.description\">创建初始管理员账户。数据库、监听器、TLS、代理和密钥设置仍由运维人员控制。</p></div><ol class=\"setup-steps\" aria-label=\"初始化进度\" data-i18n-aria-label=\"setup.progressLabel\"><li class=\"active\"><span>01</span> <span data-i18n=\"setup.progressAdmin\">管理员</span></li><li><span>02</span> <span data-i18n=\"setup.progressLogin\">登录</span></li></ol></section>", 1), Z("section", so, [
				_[5] ||= Z("div", null, [
					Z("p", {
						class: "sequence",
						"data-i18n": "setup.sequence"
					}, "01 / 管理员"),
					Z("h2", {
						id: "setup-form-title",
						"data-i18n": "setup.formTitle"
					}, "初始化访问权限"),
					Z("p", {
						class: "muted",
						"data-i18n": "setup.help"
					}, "使用运行中进程直接提供的一次性初始化令牌。")
				], -1),
				Z("form", {
					id: "setup-form",
					class: "stacked-form",
					onSubmit: Za(b, ["prevent"])
				}, [
					_[0] ||= Z("label", {
						for: "setup-username",
						"data-i18n": "setup.username"
					}, "管理员用户名", -1),
					Z("input", {
						id: "setup-username",
						ref_key: "setupUsername",
						ref: s,
						type: "text",
						autocomplete: "username",
						autocapitalize: "none",
						spellcheck: "false",
						required: ""
					}, null, 512),
					_[1] ||= Z("label", {
						for: "setup-password",
						"data-i18n": "common.password"
					}, "密码", -1),
					Z("input", {
						id: "setup-password",
						ref_key: "setupPassword",
						ref: c,
						type: "password",
						autocomplete: "new-password",
						required: ""
					}, null, 512),
					_[2] ||= Z("label", {
						for: "setup-password-confirm",
						"data-i18n": "setup.confirmPassword"
					}, "确认密码", -1),
					Z("input", {
						id: "setup-password-confirm",
						ref_key: "setupConfirm",
						ref: l,
						type: "password",
						autocomplete: "new-password",
						required: ""
					}, null, 512),
					_[3] ||= Z("label", {
						for: "setup-token",
						"data-i18n": "setup.token"
					}, "初始化令牌", -1),
					Z("input", {
						id: "setup-token",
						ref_key: "setupToken",
						ref: u,
						type: "password",
						autocomplete: "off",
						autocapitalize: "none",
						spellcheck: "false",
						inputmode: "text",
						required: ""
					}, null, 512),
					_[4] ||= Z("p", {
						class: "field-hint",
						"data-i18n": "setup.tokenHint"
					}, "43 个字符，使用规范的无填充 base64url 格式。", -1),
					Z("button", {
						id: "setup-button",
						ref_key: "setupButton",
						ref: a,
						class: "button button-primary button-wide",
						type: "submit",
						disabled: t.value || n.value,
						"data-i18n": "setup.createButton"
					}, "创建管理员", 8, co)
				], 32),
				_[6] ||= Z("p", {
					id: "setup-status",
					class: "status-line",
					role: "status",
					"aria-live": "polite"
				}, null, -1),
				Z("button", {
					id: "setup-recheck",
					class: "button button-secondary",
					type: "button",
					hidden: !n.value,
					disabled: r.value,
					"data-i18n": "setup.recheck",
					onClick: y
				}, "复查安装状态", 8, lo)
			])], 8, oo),
			Z("main", {
				id: "login-view",
				ref_key: "loginView",
				ref: m,
				class: "login-shell",
				hidden: h.value !== "login"
			}, [_[13] ||= Ci("<section class=\"login-intro\" aria-labelledby=\"login-title\"><div class=\"brand-lockup\"><span class=\"brand-mark\" aria-hidden=\"true\">GFS</span><span class=\"brand-name\" data-i18n=\"brand.name\">文件中转台</span></div><div class=\"login-statement\"><p class=\"eyebrow\" data-i18n=\"login.eyebrow\">私有文件交换</p><h1 id=\"login-title\"><span data-i18n=\"login.titleLine1\">文件流转</span><br><span data-i18n=\"login.titleLine2\">控制始终在手</span></h1><p data-i18n=\"login.description\">上传任意格式的文件，管理全部资源，并按需创建或撤销分享链接。</p></div><p class=\"system-note\"><span aria-hidden=\"true\"></span> <span data-i18n=\"login.sessionNote\">同源浏览器会话</span></p></section>", 1), Z("section", fo, [
				_[10] ||= Z("div", null, [
					Z("p", {
						class: "sequence",
						"data-i18n": "login.sequence"
					}, "01 / 身份验证"),
					Z("h2", {
						id: "sign-in-title",
						"data-i18n": "login.formTitle"
					}, "进入文件中转台"),
					Z("p", {
						class: "muted",
						"data-i18n": "login.help"
					}, "使用账户凭据继续。")
				], -1),
				Z("form", {
					id: "login-form",
					class: "stacked-form",
					onSubmit: Za(x, ["prevent"])
				}, [
					_[8] ||= Z("label", {
						for: "username",
						"data-i18n": "common.username"
					}, "用户名", -1),
					Z("input", {
						id: "username",
						ref_key: "username",
						ref: d,
						name: "username",
						type: "text",
						autocomplete: "username",
						autocapitalize: "none",
						spellcheck: "false",
						required: ""
					}, null, 512),
					_[9] ||= Z("label", {
						for: "password",
						"data-i18n": "common.password"
					}, "密码", -1),
					Z("input", {
						id: "password",
						ref_key: "password",
						ref: f,
						name: "password",
						type: "password",
						autocomplete: "current-password",
						required: ""
					}, null, 512),
					Z("button", {
						id: "login-button",
						ref_key: "loginButton",
						ref: o,
						class: "button button-primary button-wide",
						type: "submit",
						disabled: i.value,
						"data-i18n": "login.button"
					}, "登录", 8, po)
				], 32),
				_[11] ||= Z("p", {
					id: "login-status",
					class: "status-line",
					role: "status",
					"aria-live": "polite",
					"data-i18n-runtime": "login.checking",
					"data-i18n-values": "{}"
				}, "正在检查会话...", -1),
				_[12] ||= Z("a", {
					class: "login-back",
					href: "/",
					"data-i18n": "nav.public"
				}, "返回公开资源", -1)
			])], 8, uo)
		], 64));
	}
}), ho = [
	"library",
	"upload",
	"shares",
	"recycle",
	"usage",
	"token",
	"admin",
	"catalog"
], go = /* @__PURE__ */ G("library"), _o = /* @__PURE__ */ G(!1), vo = /* @__PURE__ */ G(0);
function yo(e, t = !0) {
	if (e !== "admin" || _o.value) {
		go.value = e;
		for (let t of ho) document.getElementById(`${t}-app`).hidden = t !== e;
		t && (document.getElementById("workspace")?.focus({ preventScroll: !0 }), window.scrollTo(0, 0));
	}
}
// src/WorkspaceNav.vue?vue&type=script&setup=true&lang.ts
var bo = [
	"data-panel",
	"aria-current",
	"onClick"
], xo = {
	viewBox: "0 0 24 24",
	"aria-hidden": "true"
}, So = ["d"], Co = { key: 0 }, wo = ["aria-expanded"], To = /* @__PURE__ */ Kn({
	__name: "WorkspaceNav",
	setup(e) {
		let t = /* @__PURE__ */ G(!1), n = /* @__PURE__ */ G(!1), r = [
			[
				"library",
				"我的文件",
				"My files",
				"M3 6q0-2 2-2h5l2 3h8q1 0 1 2v9q0 2-2 2H5q-2 0-2-2zM3 10h18"
			],
			[
				"upload",
				"上传",
				"Uploads",
				"M12 17V3m-6 6 6-6 6 6M3 15v5h18v-5"
			],
			[
				"shares",
				"我的分享",
				"My shares",
				"M4 12v7q0 2 2 2h12q2 0 2-2v-7M14 3l5 4-5 4M19 7H9q-3 0-3 6"
			],
			[
				"recycle",
				"回收站",
				"Recycle bin",
				"M3 6h18M6 6l1 15h10l1-15M9 6V3h6v3M10 10v7m4-7v7"
			],
			[
				"catalog",
				"公开资源",
				"Public files",
				"M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M3 12h18M12 3q-8 9 0 18 8-9 0-18"
			],
			[
				"usage",
				"用量统计",
				"Usage",
				"M3 14l3-10h12l3 10v6H3zM3 14h18M6 17h1"
			],
			[
				"token",
				"API Token",
				"API tokens",
				"M15 14a6 6 0 1 0-5-5L2 17v5h5v-3h3v-3zM16 7h.2"
			],
			[
				"admin",
				"系统管理",
				"Administration",
				"M12 2l9 4q0 13-9 16Q3 19 3 6zM8 12l3 3 5-6"
			]
		], i = $(() => r.filter(([e]) => e !== "admin" || _o.value));
		function a(e) {
			n.value = !1, yo(e);
		}
		function o(e) {
			let t = e.detail;
			_o.value = t?.authenticated && t.role === "admin", n.value = !1, yo("library", !1);
			let r = document.getElementById("language-switcher");
			t?.authenticated ? document.querySelector(".account-block").prepend(r) : document.getElementById("setup-loading").before(r);
		}
		function s() {
			t.value = document.documentElement.lang === "en";
		}
		return nr(() => {
			window.addEventListener("gfs:session", o), window.addEventListener("gfs:locale", s);
		}), rr(() => {
			window.removeEventListener("gfs:session", o), window.removeEventListener("gfs:locale", s);
		}), (e, r) => (Y(), X("div", {
			class: le(["nav-items", { expanded: n.value }]),
			onKeydown: r[1] ||= $a((e) => n.value = !1, ["esc"])
		}, [(Y(!0), X(J, null, q(i.value, ([e, n, r, i]) => (Y(), X("button", {
			key: e,
			"data-panel": e,
			"aria-current": zt(go) === e ? "page" : void 0,
			onClick: (t) => a(e)
		}, [
			(Y(), X("svg", xo, [Z("path", { d: i }, null, 8, So)])),
			Si(" " + z(t.value ? r : n), 1),
			e === "upload" && zt(vo) ? (Y(), X("span", Co, "(" + z(zt(vo)) + ")", 1)) : Q("", !0)
		], 8, bo))), 128)), Z("button", {
			class: "nav-more",
			"aria-expanded": n.value,
			onClick: r[0] ||= (e) => n.value = !n.value
		}, [r[2] ||= Z("svg", {
			viewBox: "0 0 24 24",
			"aria-hidden": "true"
		}, [Z("path", { d: "M3 6h18M3 12h18M3 18h18" })], -1), Si(z(t.value ? "More" : "更多"), 1)], 8, wo)], 34));
	}
});
// src/publications.ts
function Eo(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function Do(e, t) {
	let n = Object.keys(e).sort(), r = [...t].sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function Oo(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function ko(e) {
	return Number.isSafeInteger(e) && Number(e) >= 0;
}
function Ao(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function jo(e, t) {
	return typeof e == "string" && e.length > 0 && [...e].length <= t && e.trim() === e && !/\p{Cc}/u.test(e);
}
function Mo(e, t) {
	return typeof e == "string" && [...e].length <= t && !/\p{Cc}/u.test(e);
}
function No(e) {
	return Mo(e, 1024) && e.length > 0 && e.trim() === e && !/[\\/]/.test(e) && new TextEncoder().encode(e).length <= 1024;
}
function Po(e, t) {
	let n = new TextEncoder().encode(e), r = new TextEncoder().encode(t);
	for (let e = 0; e < Math.min(n.length, r.length); e++) if (n[e] !== r[e]) return n[e] - r[e];
	return n.length - r.length;
}
function Fo(e) {
	let t = Eo(e), n = t?.tags;
	return !!(t && Do(t, [
		"public_id",
		"name",
		"title",
		"description",
		"tags",
		"type",
		"publisher",
		"size_bytes",
		"view_count",
		"download_count",
		"published_at",
		"detail_path",
		"raw_path"
	]) && typeof t.public_id == "string" && /^[A-Za-z0-9_-]{43}$/.test(t.public_id) && No(t.name) && Mo(t.title, 255) && Mo(t.description, 4096) && Array.isArray(n) && n.length <= 100 && n.every((e, t) => jo(e, 255) && (t === 0 || Po(String(n[t - 1]), e) < 0)) && (t.type === "file" || t.type === "text" || t.type === "image") && jo(t.publisher, 191) && ko(t.size_bytes) && ko(t.view_count) && ko(t.download_count) && Ao(t.published_at) && t.detail_path === `/r/${t.public_id}` && typeof t.raw_path == "string" && RegExp(`^/u/${t.public_id}/[^/?#]+$`).test(t.raw_path));
}
function Io(e) {
	if (!Fo(e)) throw Error("invalid publication response");
	return e;
}
function Lo(e) {
	let t = Eo(e);
	if (!t || !Do(t, ["publication"])) throw Error("invalid publication response");
	return Io(t.publication);
}
function Ro(e) {
	let t = Eo(e);
	if (!t || !Do(t, [
		"publications",
		"has_more",
		"next_cursor"
	]) || !Array.isArray(t.publications) || !t.publications.every(Fo) || typeof t.has_more != "boolean" || !(t.next_cursor === null || typeof t.next_cursor == "string" && t.next_cursor.length > 0 && t.next_cursor.length <= 4096) || t.has_more !== (typeof t.next_cursor == "string")) throw Error("invalid publication page response");
	return t;
}
function zo(e, t) {
	let n = Eo(e);
	if (!Oo(t) || !n || !Do(n, [
		"resource_id",
		"publication",
		"active_block"
	]) || n.resource_id !== t) throw Error("invalid publication management response");
	let r = Eo(n.publication);
	if (n.publication !== null && (!r || !Do(r, [
		"id",
		"public_id",
		"state",
		"publisher",
		"view_count",
		"download_count",
		"published_at"
	]) || !Oo(r.id) || typeof r.public_id != "string" || !/^[A-Za-z0-9_-]{43}$/.test(r.public_id) || r.state !== "active" && r.state !== "unpublished" && r.state !== "hidden" || !jo(r.publisher, 191) || !ko(r.view_count) || !ko(r.download_count) || !Ao(r.published_at))) throw Error("invalid publication management response");
	let i = Eo(n.active_block);
	if (n.active_block !== null && (!i || !Do(i, ["reason", "blocked_at"]) || !jo(i.reason, 1024) || !Ao(i.blocked_at)) || r && i) throw Error("invalid publication management response");
	return n;
}
function Bo(e) {
	for (let [t, n] of Object.entries(e)) if (!(t === "q" || t === "tag" || t === "publisher" ? jo(n, t === "publisher" ? 191 : 255) && n.isWellFormed() : t === "type" ? [
		"file",
		"text",
		"image"
	].includes(n) : t === "sort" ? [
		"latest",
		"views",
		"downloads"
	].includes(n) : t === "limit" ? /^[1-9][0-9]*$/.test(n) && Number(n) <= 100 : t === "cursor" && /^[A-Za-z0-9_.-]{1,4096}$/.test(n))) throw Error("invalid public publication query");
	return new URLSearchParams(e).toString().replaceAll("+", "%20");
}
// src/stats.ts
function Vo(e) {
	return Number.isSafeInteger(e) && Number(e) >= 0;
}
function Ho(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function Uo(e, t) {
	let n = Object.keys(e).sort(), r = [...t].sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function Wo(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function Go(e) {
	let t = e, n = t?.storage, r = t?.monthly_egress, i = [
		n?.committed_bytes,
		n?.reserved_bytes,
		n?.limit_bytes,
		n?.committed_count,
		n?.reserved_count,
		n?.limit_count
	], a = [
		r?.committed_bytes,
		r?.reserved_bytes,
		r?.limit_bytes
	];
	if (!n || !r || !i.every(Vo) || !a.every(Vo) || !Vo(t?.effective_download_bandwidth_bps) || typeof r.period_start_utc != "string" || typeof r.period_end_utc != "string") throw Error("invalid usage response");
	return t;
}
function Ko(e) {
	let t = Ho(e), n = Ho(t?.storage), r = Ho(t?.monthly_egress);
	if (!t || !Uo(t, ["storage", "monthly_egress"]) || !n || !Uo(n, [
		"committed_bytes",
		"reserved_bytes",
		"committed_count",
		"reserved_count"
	]) || !Object.values(n).every(Vo) || !r || !Uo(r, [
		"period_start_utc",
		"period_end_utc",
		"committed_bytes",
		"reserved_bytes"
	]) || !Vo(r.committed_bytes) || !Vo(r.reserved_bytes) || !Wo(r.period_start_utc) || !Wo(r.period_end_utc) || Date.parse(r.period_start_utc) >= Date.parse(r.period_end_utc)) throw Error("invalid admin stats response");
	return t;
}
function qo(e, t) {
	let n = Ho(e), r = /* @__PURE__ */ Error("invalid publication stats");
	if (!n || !Uo(n, [
		"as_of_utc",
		"has_history",
		"daily",
		"top"
	]) || !Wo(n.as_of_utc) || typeof n.has_history != "boolean" || !Array.isArray(n.daily) || n.daily.length !== t || !Array.isArray(n.top) || n.top.length > 20) throw r;
	let i = 0, a = 0, o = 0;
	for (let [e, o] of n.daily.entries()) {
		let s = Ho(o), c = (/* @__PURE__ */ new Date(Date.parse(n.as_of_utc) - (t - 1 - e) * 864e5)).toISOString().slice(0, 10);
		if (!s || !Uo(s, [
			"date",
			"views",
			"downloads"
		]) || s.date !== c || !Vo(s.views) || !Vo(s.downloads)) throw r;
		i += s.views, a += s.downloads;
	}
	if (!Number.isSafeInteger(i) || !Number.isSafeInteger(a) || !n.has_history && (i || a)) throw r;
	for (let e of n.top) {
		let t = Ho(e);
		if (!t || !Uo(t, [
			"publication_id",
			"name",
			"views",
			"downloads"
		]) || !Vo(t.publication_id) || t.publication_id <= o || typeof t.name != "string" || !t.name || [...t.name].length > 1024 || !Vo(t.views) || !Vo(t.downloads) || !t.views && !t.downloads || (o = t.publication_id, i -= t.views, a -= t.downloads, i < 0 || a < 0)) throw r;
	}
	return e;
}
function Jo(e, t, n) {
	return n === 0 ? null : Math.min(100, Math.round((e + t) / n * 100));
}
function Yo(e, t) {
	if (e < 1024) return `${e} B`;
	let n = [
		"KiB",
		"MiB",
		"GiB",
		"TiB"
	], r = e, i = -1;
	do
		r /= 1024, i += 1;
	while (r >= 1024 && i < n.length - 1);
	return `${new Intl.NumberFormat(t, { maximumFractionDigits: 1 }).format(r)} ${n[i]}`;
}
// src/ImagePreview.vue?vue&type=script&setup=true&lang.ts
var Xo = { class: "image-preview" }, Zo = {
	key: 0,
	role: "status"
}, Qo = ["src", "alt"], $o = /* @__PURE__ */ Kn({
	__name: "ImagePreview",
	props: {
		src: {},
		name: {},
		unavailable: {}
	},
	setup(e) {
		let t = /* @__PURE__ */ G(!1);
		return (n, r) => (Y(), X("div", Xo, [t.value ? (Y(), X("p", Zo, z(e.unavailable), 1)) : (Y(), X("img", {
			key: 1,
			src: e.src,
			alt: e.name,
			width: "256",
			height: "256",
			loading: "lazy",
			decoding: "async",
			referrerpolicy: "no-referrer",
			onError: r[0] ||= (e) => t.value = !0
		}, null, 40, Qo))]));
	}
}), es = function(e, t) {
	let n = e, r = ns[t], i = null, a = 0, o = null, s = [], c = {}, l = function(e, t) {
		a = n * 4 + 17, i = function(e) {
			let t = Array(e);
			for (let n = 0; n < e; n += 1) {
				t[n] = Array(e);
				for (let r = 0; r < e; r += 1) t[n][r] = null;
			}
			return t;
		}(a), u(0, 0), u(a - 7, 0), u(0, a - 7), p(), f(), h(e, t), n >= 7 && m(e), o ??= v(n, r, s), g(o, t);
	}, u = function(e, t) {
		for (let n = -1; n <= 7; n += 1) if (!(e + n <= -1 || a <= e + n)) for (let r = -1; r <= 7; r += 1) t + r <= -1 || a <= t + r || (0 <= n && n <= 6 && (r == 0 || r == 6) || 0 <= r && r <= 6 && (n == 0 || n == 6) || 2 <= n && n <= 4 && 2 <= r && r <= 4 ? i[e + n][t + r] = !0 : i[e + n][t + r] = !1);
	}, d = function() {
		let e = 0, t = 0;
		for (let n = 0; n < 8; n += 1) {
			l(!0, n);
			let r = is.getLostPoint(c);
			(n == 0 || e > r) && (e = r, t = n);
		}
		return t;
	}, f = function() {
		for (let e = 8; e < a - 8; e += 1) i[e][6] ?? (i[e][6] = e % 2 == 0);
		for (let e = 8; e < a - 8; e += 1) i[6][e] ?? (i[6][e] = e % 2 == 0);
	}, p = function() {
		let e = is.getPatternPosition(n);
		for (let t = 0; t < e.length; t += 1) for (let n = 0; n < e.length; n += 1) {
			let r = e[t], a = e[n];
			if (i[r][a] == null) for (let e = -2; e <= 2; e += 1) for (let t = -2; t <= 2; t += 1) e == -2 || e == 2 || t == -2 || t == 2 || e == 0 && t == 0 ? i[r + e][a + t] = !0 : i[r + e][a + t] = !1;
		}
	}, m = function(e) {
		let t = is.getBCHTypeNumber(n);
		for (let n = 0; n < 18; n += 1) {
			let r = !e && (t >> n & 1) == 1;
			i[Math.floor(n / 3)][n % 3 + a - 8 - 3] = r;
		}
		for (let n = 0; n < 18; n += 1) {
			let r = !e && (t >> n & 1) == 1;
			i[n % 3 + a - 8 - 3][Math.floor(n / 3)] = r;
		}
	}, h = function(e, t) {
		let n = r << 3 | t, o = is.getBCHTypeInfo(n);
		for (let t = 0; t < 15; t += 1) {
			let n = !e && (o >> t & 1) == 1;
			t < 6 ? i[t][8] = n : t < 8 ? i[t + 1][8] = n : i[a - 15 + t][8] = n;
		}
		for (let t = 0; t < 15; t += 1) {
			let n = !e && (o >> t & 1) == 1;
			t < 8 ? i[8][a - t - 1] = n : t < 9 ? i[8][15 - t - 1 + 1] = n : i[8][15 - t - 1] = n;
		}
		i[a - 8][8] = !e;
	}, g = function(e, t) {
		let n = -1, r = a - 1, o = 7, s = 0, c = is.getMaskFunction(t);
		for (let t = a - 1; t > 0; t -= 2) for (t == 6 && --t;;) {
			for (let n = 0; n < 2; n += 1) if (i[r][t - n] == null) {
				let a = !1;
				s < e.length && (a = (e[s] >>> o & 1) == 1), c(r, t - n) && (a = !a), i[r][t - n] = a, --o, o == -1 && (s += 1, o = 7);
			}
			if (r += n, r < 0 || a <= r) {
				r -= n, n = -n;
				break;
			}
		}
	}, _ = function(e, t) {
		let n = 0, r = 0, i = 0, a = Array(t.length), o = Array(t.length);
		for (let s = 0; s < t.length; s += 1) {
			let c = t[s].dataCount, l = t[s].totalCount - c;
			r = Math.max(r, c), i = Math.max(i, l), a[s] = Array(c);
			for (let t = 0; t < a[s].length; t += 1) a[s][t] = 255 & e.getBuffer()[t + n];
			n += c;
			let u = is.getErrorCorrectPolynomial(l), d = os(a[s], u.getLength() - 1).mod(u);
			o[s] = Array(u.getLength() - 1);
			for (let e = 0; e < o[s].length; e += 1) {
				let t = e + d.getLength() - o[s].length;
				o[s][e] = t >= 0 ? d.getAt(t) : 0;
			}
		}
		let s = 0;
		for (let e = 0; e < t.length; e += 1) s += t[e].totalCount;
		let c = Array(s), l = 0;
		for (let e = 0; e < r; e += 1) for (let n = 0; n < t.length; n += 1) e < a[n].length && (c[l] = a[n][e], l += 1);
		for (let e = 0; e < i; e += 1) for (let n = 0; n < t.length; n += 1) e < o[n].length && (c[l] = o[n][e], l += 1);
		return c;
	}, v = function(e, t, n) {
		let r = ss.getRSBlocks(e, t), i = cs();
		for (let t = 0; t < n.length; t += 1) {
			let r = n[t];
			i.put(r.getMode(), 4), i.put(r.getLength(), is.getLengthInBits(r.getMode(), e)), r.write(i);
		}
		let a = 0;
		for (let e = 0; e < r.length; e += 1) a += r[e].dataCount;
		if (i.getLengthInBits() > a * 8) throw "code length overflow. (" + i.getLengthInBits() + ">" + a * 8 + ")";
		for (i.getLengthInBits() + 4 <= a * 8 && i.put(0, 4); i.getLengthInBits() % 8 != 0;) i.putBit(!1);
		for (; !(i.getLengthInBits() >= a * 8 || (i.put(236, 8), i.getLengthInBits() >= a * 8));) i.put(17, 8);
		return _(i, r);
	};
	c.addData = function(e, t) {
		t ||= "Byte";
		let n = null;
		switch (t) {
			case "Numeric":
				n = ls(e);
				break;
			case "Alphanumeric":
				n = us(e);
				break;
			case "Byte":
				n = ds(e);
				break;
			case "Kanji":
				n = fs(e);
				break;
			default: throw "mode:" + t;
		}
		s.push(n), o = null;
	}, c.isDark = function(e, t) {
		if (e < 0 || a <= e || t < 0 || a <= t) throw e + "," + t;
		return i[e][t];
	}, c.getModuleCount = function() {
		return a;
	}, c.make = function() {
		if (n < 1) {
			let e = 1;
			for (; e < 40; e++) {
				let t = ss.getRSBlocks(e, r), n = cs();
				for (let t = 0; t < s.length; t++) {
					let r = s[t];
					n.put(r.getMode(), 4), n.put(r.getLength(), is.getLengthInBits(r.getMode(), e)), r.write(n);
				}
				let i = 0;
				for (let e = 0; e < t.length; e++) i += t[e].dataCount;
				if (n.getLengthInBits() <= i * 8) break;
			}
			n = e;
		}
		l(!1, d());
	}, c.createTableTag = function(e, t) {
		e ||= 2, t = t === void 0 ? e * 4 : t;
		let n = "";
		n += "<table style=\"", n += " border-width: 0px; border-style: none;", n += " border-collapse: collapse;", n += " padding: 0px; margin: " + t + "px;", n += "\">", n += "<tbody>";
		for (let t = 0; t < c.getModuleCount(); t += 1) {
			n += "<tr>";
			for (let r = 0; r < c.getModuleCount(); r += 1) n += "<td style=\"", n += " border-width: 0px; border-style: none;", n += " border-collapse: collapse;", n += " padding: 0px; margin: 0px;", n += " width: " + e + "px;", n += " height: " + e + "px;", n += " background-color: ", n += c.isDark(t, r) ? "#000000" : "#ffffff", n += ";", n += "\"/>";
			n += "</tr>";
		}
		return n += "</tbody>", n += "</table>", n;
	}, c.createSvgTag = function(e, t, n, r) {
		let i = {};
		typeof arguments[0] == "object" && (i = arguments[0], e = i.cellSize, t = i.margin, n = i.alt, r = i.title), e ||= 2, t = t === void 0 ? e * 4 : t, n = typeof n == "string" ? { text: n } : n || {}, n.text = n.text || null, n.id = n.text ? n.id || "qrcode-description" : null, r = typeof r == "string" ? { text: r } : r || {}, r.text = r.text || null, r.id = r.text ? r.id || "qrcode-title" : null;
		let a = c.getModuleCount() * e + t * 2, o, s, l, u, d = "", f;
		for (f = "l" + e + ",0 0," + e + " -" + e + ",0 0,-" + e + "z ", d += "<svg version=\"1.1\" xmlns=\"http://www.w3.org/2000/svg\"", d += i.scalable ? "" : " width=\"" + a + "px\" height=\"" + a + "px\"", d += " viewBox=\"0 0 " + a + " " + a + "\" ", d += " preserveAspectRatio=\"xMinYMin meet\"", d += r.text || n.text ? " role=\"img\" aria-labelledby=\"" + y([r.id, n.id].join(" ").trim()) + "\"" : "", d += ">", d += r.text ? "<title id=\"" + y(r.id) + "\">" + y(r.text) + "</title>" : "", d += n.text ? "<description id=\"" + y(n.id) + "\">" + y(n.text) + "</description>" : "", d += "<rect width=\"100%\" height=\"100%\" fill=\"white\" cx=\"0\" cy=\"0\"/>", d += "<path d=\"", l = 0; l < c.getModuleCount(); l += 1) for (u = l * e + t, o = 0; o < c.getModuleCount(); o += 1) c.isDark(l, o) && (s = o * e + t, d += "M" + s + "," + u + f);
		return d += "\" stroke=\"transparent\" fill=\"black\"/>", d += "</svg>", d;
	}, c.createDataURL = function(e, t) {
		e ||= 2, t = t === void 0 ? e * 4 : t;
		let n = c.getModuleCount() * e + t * 2, r = t, i = n - t;
		return _s(n, n, function(t, n) {
			if (r <= t && t < i && r <= n && n < i) {
				let i = Math.floor((t - r) / e), a = Math.floor((n - r) / e);
				return +!c.isDark(a, i);
			}
			return 1;
		});
	}, c.createImgTag = function(e, t, n) {
		e ||= 2, t = t === void 0 ? e * 4 : t;
		let r = c.getModuleCount() * e + t * 2, i = "";
		return i += "<img", i += " src=\"", i += c.createDataURL(e, t), i += "\"", i += " width=\"", i += r, i += "\"", i += " height=\"", i += r, i += "\"", n && (i += " alt=\"", i += y(n), i += "\""), i += "/>", i;
	};
	let y = function(e) {
		let t = "";
		for (let n = 0; n < e.length; n += 1) {
			let r = e.charAt(n);
			switch (r) {
				case "<":
					t += "&lt;";
					break;
				case ">":
					t += "&gt;";
					break;
				case "&":
					t += "&amp;";
					break;
				case "\"":
					t += "&quot;";
					break;
				default: t += r;
			}
		}
		return t;
	}, b = function(e) {
		e = e === void 0 ? 2 : e;
		let t = c.getModuleCount() * 1 + e * 2, n = e, r = t - e, i, a, o, s, l, u = {
			"██": "█",
			"█ ": "▀",
			" █": "▄",
			"  ": " "
		}, d = {
			"██": "▀",
			"█ ": "▀",
			" █": " ",
			"  ": " "
		}, f = "";
		for (i = 0; i < t; i += 2) {
			for (o = Math.floor((i - n) / 1), s = Math.floor((i + 1 - n) / 1), a = 0; a < t; a += 1) l = "█", n <= a && a < r && n <= i && i < r && c.isDark(o, Math.floor((a - n) / 1)) && (l = " "), n <= a && a < r && n <= i + 1 && i + 1 < r && c.isDark(s, Math.floor((a - n) / 1)) ? l += " " : l += "█", f += e < 1 && i + 1 >= r ? d[l] : u[l];
			f += "\n";
		}
		return t % 2 && e > 0 ? f.substring(0, f.length - t - 1) + Array(t + 1).join("▀") : f.substring(0, f.length - 1);
	};
	return c.createASCII = function(e, t) {
		if (e ||= 1, e < 2) return b(t);
		--e, t = t === void 0 ? e * 2 : t;
		let n = c.getModuleCount() * e + t * 2, r = t, i = n - t, a, o, s, l, u = Array(e + 1).join("██"), d = Array(e + 1).join("  "), f = "", p = "";
		for (a = 0; a < n; a += 1) {
			for (s = Math.floor((a - r) / e), p = "", o = 0; o < n; o += 1) l = 1, r <= o && o < i && r <= a && a < i && c.isDark(s, Math.floor((o - r) / e)) && (l = 0), p += l ? u : d;
			for (s = 0; s < e; s += 1) f += p + "\n";
		}
		return f.substring(0, f.length - 1);
	}, c.renderTo2dContext = function(e, t) {
		t ||= 2;
		let n = c.getModuleCount();
		for (let r = 0; r < n; r++) for (let i = 0; i < n; i++) e.fillStyle = c.isDark(r, i) ? "black" : "white", e.fillRect(i * t, r * t, t, t);
	}, c;
};
es.stringToBytes = function(e) {
	let t = [];
	for (let n = 0; n < e.length; n += 1) {
		let r = e.charCodeAt(n);
		t.push(r & 255);
	}
	return t;
}, es.createStringToBytes = function(e, t) {
	let n = function() {
		let n = hs(e), r = function() {
			let e = n.read();
			if (e == -1) throw "eof";
			return e;
		}, i = 0, a = {};
		for (;;) {
			let e = n.read();
			if (e == -1) break;
			let t = r(), o = r(), s = r(), c = String.fromCharCode(e << 8 | t);
			a[c] = o << 8 | s, i += 1;
		}
		if (i != t) throw i + " != " + t;
		return a;
	}();
	return function(e) {
		let t = [];
		for (let r = 0; r < e.length; r += 1) {
			let i = e.charCodeAt(r);
			if (i < 128) t.push(i);
			else {
				let i = n[e.charAt(r)];
				typeof i == "number" ? (i & 255) == i ? t.push(i) : (t.push(i >>> 8), t.push(i & 255)) : t.push(63);
			}
		}
		return t;
	};
};
var ts = {
	MODE_NUMBER: 1,
	MODE_ALPHA_NUM: 2,
	MODE_8BIT_BYTE: 4,
	MODE_KANJI: 8
}, ns = {
	L: 1,
	M: 0,
	Q: 3,
	H: 2
}, rs = {
	PATTERN000: 0,
	PATTERN001: 1,
	PATTERN010: 2,
	PATTERN011: 3,
	PATTERN100: 4,
	PATTERN101: 5,
	PATTERN110: 6,
	PATTERN111: 7
}, is = function() {
	let e = [
		[],
		[6, 18],
		[6, 22],
		[6, 26],
		[6, 30],
		[6, 34],
		[
			6,
			22,
			38
		],
		[
			6,
			24,
			42
		],
		[
			6,
			26,
			46
		],
		[
			6,
			28,
			50
		],
		[
			6,
			30,
			54
		],
		[
			6,
			32,
			58
		],
		[
			6,
			34,
			62
		],
		[
			6,
			26,
			46,
			66
		],
		[
			6,
			26,
			48,
			70
		],
		[
			6,
			26,
			50,
			74
		],
		[
			6,
			30,
			54,
			78
		],
		[
			6,
			30,
			56,
			82
		],
		[
			6,
			30,
			58,
			86
		],
		[
			6,
			34,
			62,
			90
		],
		[
			6,
			28,
			50,
			72,
			94
		],
		[
			6,
			26,
			50,
			74,
			98
		],
		[
			6,
			30,
			54,
			78,
			102
		],
		[
			6,
			28,
			54,
			80,
			106
		],
		[
			6,
			32,
			58,
			84,
			110
		],
		[
			6,
			30,
			58,
			86,
			114
		],
		[
			6,
			34,
			62,
			90,
			118
		],
		[
			6,
			26,
			50,
			74,
			98,
			122
		],
		[
			6,
			30,
			54,
			78,
			102,
			126
		],
		[
			6,
			26,
			52,
			78,
			104,
			130
		],
		[
			6,
			30,
			56,
			82,
			108,
			134
		],
		[
			6,
			34,
			60,
			86,
			112,
			138
		],
		[
			6,
			30,
			58,
			86,
			114,
			142
		],
		[
			6,
			34,
			62,
			90,
			118,
			146
		],
		[
			6,
			30,
			54,
			78,
			102,
			126,
			150
		],
		[
			6,
			24,
			50,
			76,
			102,
			128,
			154
		],
		[
			6,
			28,
			54,
			80,
			106,
			132,
			158
		],
		[
			6,
			32,
			58,
			84,
			110,
			136,
			162
		],
		[
			6,
			26,
			54,
			82,
			110,
			138,
			166
		],
		[
			6,
			30,
			58,
			86,
			114,
			142,
			170
		]
	], t = 1335, n = 7973, r = {}, i = function(e) {
		let t = 0;
		for (; e != 0;) t += 1, e >>>= 1;
		return t;
	};
	return r.getBCHTypeInfo = function(e) {
		let n = e << 10;
		for (; i(n) - i(t) >= 0;) n ^= t << i(n) - i(t);
		return (e << 10 | n) ^ 21522;
	}, r.getBCHTypeNumber = function(e) {
		let t = e << 12;
		for (; i(t) - i(n) >= 0;) t ^= n << i(t) - i(n);
		return e << 12 | t;
	}, r.getPatternPosition = function(t) {
		return e[t - 1];
	}, r.getMaskFunction = function(e) {
		switch (e) {
			case rs.PATTERN000: return function(e, t) {
				return (e + t) % 2 == 0;
			};
			case rs.PATTERN001: return function(e, t) {
				return e % 2 == 0;
			};
			case rs.PATTERN010: return function(e, t) {
				return t % 3 == 0;
			};
			case rs.PATTERN011: return function(e, t) {
				return (e + t) % 3 == 0;
			};
			case rs.PATTERN100: return function(e, t) {
				return (Math.floor(e / 2) + Math.floor(t / 3)) % 2 == 0;
			};
			case rs.PATTERN101: return function(e, t) {
				return e * t % 2 + e * t % 3 == 0;
			};
			case rs.PATTERN110: return function(e, t) {
				return (e * t % 2 + e * t % 3) % 2 == 0;
			};
			case rs.PATTERN111: return function(e, t) {
				return (e * t % 3 + (e + t) % 2) % 2 == 0;
			};
			default: throw "bad maskPattern:" + e;
		}
	}, r.getErrorCorrectPolynomial = function(e) {
		let t = os([1], 0);
		for (let n = 0; n < e; n += 1) t = t.multiply(os([1, as.gexp(n)], 0));
		return t;
	}, r.getLengthInBits = function(e, t) {
		if (1 <= t && t < 10) switch (e) {
			case ts.MODE_NUMBER: return 10;
			case ts.MODE_ALPHA_NUM: return 9;
			case ts.MODE_8BIT_BYTE: return 8;
			case ts.MODE_KANJI: return 8;
			default: throw "mode:" + e;
		}
		else if (t < 27) switch (e) {
			case ts.MODE_NUMBER: return 12;
			case ts.MODE_ALPHA_NUM: return 11;
			case ts.MODE_8BIT_BYTE: return 16;
			case ts.MODE_KANJI: return 10;
			default: throw "mode:" + e;
		}
		else if (t < 41) switch (e) {
			case ts.MODE_NUMBER: return 14;
			case ts.MODE_ALPHA_NUM: return 13;
			case ts.MODE_8BIT_BYTE: return 16;
			case ts.MODE_KANJI: return 12;
			default: throw "mode:" + e;
		}
		else throw "type:" + t;
	}, r.getLostPoint = function(e) {
		let t = e.getModuleCount(), n = 0;
		for (let r = 0; r < t; r += 1) for (let i = 0; i < t; i += 1) {
			let a = 0, o = e.isDark(r, i);
			for (let n = -1; n <= 1; n += 1) if (!(r + n < 0 || t <= r + n)) for (let s = -1; s <= 1; s += 1) i + s < 0 || t <= i + s || (n != 0 || s != 0) && o == e.isDark(r + n, i + s) && (a += 1);
			a > 5 && (n += 3 + a - 5);
		}
		for (let r = 0; r < t - 1; r += 1) for (let i = 0; i < t - 1; i += 1) {
			let t = 0;
			e.isDark(r, i) && (t += 1), e.isDark(r + 1, i) && (t += 1), e.isDark(r, i + 1) && (t += 1), e.isDark(r + 1, i + 1) && (t += 1), (t == 0 || t == 4) && (n += 3);
		}
		for (let r = 0; r < t; r += 1) for (let i = 0; i < t - 6; i += 1) e.isDark(r, i) && !e.isDark(r, i + 1) && e.isDark(r, i + 2) && e.isDark(r, i + 3) && e.isDark(r, i + 4) && !e.isDark(r, i + 5) && e.isDark(r, i + 6) && (n += 40);
		for (let r = 0; r < t; r += 1) for (let i = 0; i < t - 6; i += 1) e.isDark(i, r) && !e.isDark(i + 1, r) && e.isDark(i + 2, r) && e.isDark(i + 3, r) && e.isDark(i + 4, r) && !e.isDark(i + 5, r) && e.isDark(i + 6, r) && (n += 40);
		let r = 0;
		for (let n = 0; n < t; n += 1) for (let i = 0; i < t; i += 1) e.isDark(i, n) && (r += 1);
		let i = Math.abs(100 * r / t / t - 50) / 5;
		return n += i * 10, n;
	}, r;
}(), as = function() {
	let e = Array(256), t = Array(256);
	for (let t = 0; t < 8; t += 1) e[t] = 1 << t;
	for (let t = 8; t < 256; t += 1) e[t] = e[t - 4] ^ e[t - 5] ^ e[t - 6] ^ e[t - 8];
	for (let n = 0; n < 255; n += 1) t[e[n]] = n;
	let n = {};
	return n.glog = function(e) {
		if (e < 1) throw "glog(" + e + ")";
		return t[e];
	}, n.gexp = function(t) {
		for (; t < 0;) t += 255;
		for (; t >= 256;) t -= 255;
		return e[t];
	}, n;
}(), os = function(e, t) {
	if (e.length === void 0) throw e.length + "/" + t;
	let n = function() {
		let n = 0;
		for (; n < e.length && e[n] == 0;) n += 1;
		let r = Array(e.length - n + t);
		for (let t = 0; t < e.length - n; t += 1) r[t] = e[t + n];
		return r;
	}(), r = {};
	return r.getAt = function(e) {
		return n[e];
	}, r.getLength = function() {
		return n.length;
	}, r.multiply = function(e) {
		let t = Array(r.getLength() + e.getLength() - 1);
		for (let n = 0; n < r.getLength(); n += 1) for (let i = 0; i < e.getLength(); i += 1) t[n + i] ^= as.gexp(as.glog(r.getAt(n)) + as.glog(e.getAt(i)));
		return os(t, 0);
	}, r.mod = function(e) {
		if (r.getLength() - e.getLength() < 0) return r;
		let t = as.glog(r.getAt(0)) - as.glog(e.getAt(0)), n = Array(r.getLength());
		for (let e = 0; e < r.getLength(); e += 1) n[e] = r.getAt(e);
		for (let r = 0; r < e.getLength(); r += 1) n[r] ^= as.gexp(as.glog(e.getAt(r)) + t);
		return os(n, 0).mod(e);
	}, r;
}, ss = function() {
	let e = [
		[
			1,
			26,
			19
		],
		[
			1,
			26,
			16
		],
		[
			1,
			26,
			13
		],
		[
			1,
			26,
			9
		],
		[
			1,
			44,
			34
		],
		[
			1,
			44,
			28
		],
		[
			1,
			44,
			22
		],
		[
			1,
			44,
			16
		],
		[
			1,
			70,
			55
		],
		[
			1,
			70,
			44
		],
		[
			2,
			35,
			17
		],
		[
			2,
			35,
			13
		],
		[
			1,
			100,
			80
		],
		[
			2,
			50,
			32
		],
		[
			2,
			50,
			24
		],
		[
			4,
			25,
			9
		],
		[
			1,
			134,
			108
		],
		[
			2,
			67,
			43
		],
		[
			2,
			33,
			15,
			2,
			34,
			16
		],
		[
			2,
			33,
			11,
			2,
			34,
			12
		],
		[
			2,
			86,
			68
		],
		[
			4,
			43,
			27
		],
		[
			4,
			43,
			19
		],
		[
			4,
			43,
			15
		],
		[
			2,
			98,
			78
		],
		[
			4,
			49,
			31
		],
		[
			2,
			32,
			14,
			4,
			33,
			15
		],
		[
			4,
			39,
			13,
			1,
			40,
			14
		],
		[
			2,
			121,
			97
		],
		[
			2,
			60,
			38,
			2,
			61,
			39
		],
		[
			4,
			40,
			18,
			2,
			41,
			19
		],
		[
			4,
			40,
			14,
			2,
			41,
			15
		],
		[
			2,
			146,
			116
		],
		[
			3,
			58,
			36,
			2,
			59,
			37
		],
		[
			4,
			36,
			16,
			4,
			37,
			17
		],
		[
			4,
			36,
			12,
			4,
			37,
			13
		],
		[
			2,
			86,
			68,
			2,
			87,
			69
		],
		[
			4,
			69,
			43,
			1,
			70,
			44
		],
		[
			6,
			43,
			19,
			2,
			44,
			20
		],
		[
			6,
			43,
			15,
			2,
			44,
			16
		],
		[
			4,
			101,
			81
		],
		[
			1,
			80,
			50,
			4,
			81,
			51
		],
		[
			4,
			50,
			22,
			4,
			51,
			23
		],
		[
			3,
			36,
			12,
			8,
			37,
			13
		],
		[
			2,
			116,
			92,
			2,
			117,
			93
		],
		[
			6,
			58,
			36,
			2,
			59,
			37
		],
		[
			4,
			46,
			20,
			6,
			47,
			21
		],
		[
			7,
			42,
			14,
			4,
			43,
			15
		],
		[
			4,
			133,
			107
		],
		[
			8,
			59,
			37,
			1,
			60,
			38
		],
		[
			8,
			44,
			20,
			4,
			45,
			21
		],
		[
			12,
			33,
			11,
			4,
			34,
			12
		],
		[
			3,
			145,
			115,
			1,
			146,
			116
		],
		[
			4,
			64,
			40,
			5,
			65,
			41
		],
		[
			11,
			36,
			16,
			5,
			37,
			17
		],
		[
			11,
			36,
			12,
			5,
			37,
			13
		],
		[
			5,
			109,
			87,
			1,
			110,
			88
		],
		[
			5,
			65,
			41,
			5,
			66,
			42
		],
		[
			5,
			54,
			24,
			7,
			55,
			25
		],
		[
			11,
			36,
			12,
			7,
			37,
			13
		],
		[
			5,
			122,
			98,
			1,
			123,
			99
		],
		[
			7,
			73,
			45,
			3,
			74,
			46
		],
		[
			15,
			43,
			19,
			2,
			44,
			20
		],
		[
			3,
			45,
			15,
			13,
			46,
			16
		],
		[
			1,
			135,
			107,
			5,
			136,
			108
		],
		[
			10,
			74,
			46,
			1,
			75,
			47
		],
		[
			1,
			50,
			22,
			15,
			51,
			23
		],
		[
			2,
			42,
			14,
			17,
			43,
			15
		],
		[
			5,
			150,
			120,
			1,
			151,
			121
		],
		[
			9,
			69,
			43,
			4,
			70,
			44
		],
		[
			17,
			50,
			22,
			1,
			51,
			23
		],
		[
			2,
			42,
			14,
			19,
			43,
			15
		],
		[
			3,
			141,
			113,
			4,
			142,
			114
		],
		[
			3,
			70,
			44,
			11,
			71,
			45
		],
		[
			17,
			47,
			21,
			4,
			48,
			22
		],
		[
			9,
			39,
			13,
			16,
			40,
			14
		],
		[
			3,
			135,
			107,
			5,
			136,
			108
		],
		[
			3,
			67,
			41,
			13,
			68,
			42
		],
		[
			15,
			54,
			24,
			5,
			55,
			25
		],
		[
			15,
			43,
			15,
			10,
			44,
			16
		],
		[
			4,
			144,
			116,
			4,
			145,
			117
		],
		[
			17,
			68,
			42
		],
		[
			17,
			50,
			22,
			6,
			51,
			23
		],
		[
			19,
			46,
			16,
			6,
			47,
			17
		],
		[
			2,
			139,
			111,
			7,
			140,
			112
		],
		[
			17,
			74,
			46
		],
		[
			7,
			54,
			24,
			16,
			55,
			25
		],
		[
			34,
			37,
			13
		],
		[
			4,
			151,
			121,
			5,
			152,
			122
		],
		[
			4,
			75,
			47,
			14,
			76,
			48
		],
		[
			11,
			54,
			24,
			14,
			55,
			25
		],
		[
			16,
			45,
			15,
			14,
			46,
			16
		],
		[
			6,
			147,
			117,
			4,
			148,
			118
		],
		[
			6,
			73,
			45,
			14,
			74,
			46
		],
		[
			11,
			54,
			24,
			16,
			55,
			25
		],
		[
			30,
			46,
			16,
			2,
			47,
			17
		],
		[
			8,
			132,
			106,
			4,
			133,
			107
		],
		[
			8,
			75,
			47,
			13,
			76,
			48
		],
		[
			7,
			54,
			24,
			22,
			55,
			25
		],
		[
			22,
			45,
			15,
			13,
			46,
			16
		],
		[
			10,
			142,
			114,
			2,
			143,
			115
		],
		[
			19,
			74,
			46,
			4,
			75,
			47
		],
		[
			28,
			50,
			22,
			6,
			51,
			23
		],
		[
			33,
			46,
			16,
			4,
			47,
			17
		],
		[
			8,
			152,
			122,
			4,
			153,
			123
		],
		[
			22,
			73,
			45,
			3,
			74,
			46
		],
		[
			8,
			53,
			23,
			26,
			54,
			24
		],
		[
			12,
			45,
			15,
			28,
			46,
			16
		],
		[
			3,
			147,
			117,
			10,
			148,
			118
		],
		[
			3,
			73,
			45,
			23,
			74,
			46
		],
		[
			4,
			54,
			24,
			31,
			55,
			25
		],
		[
			11,
			45,
			15,
			31,
			46,
			16
		],
		[
			7,
			146,
			116,
			7,
			147,
			117
		],
		[
			21,
			73,
			45,
			7,
			74,
			46
		],
		[
			1,
			53,
			23,
			37,
			54,
			24
		],
		[
			19,
			45,
			15,
			26,
			46,
			16
		],
		[
			5,
			145,
			115,
			10,
			146,
			116
		],
		[
			19,
			75,
			47,
			10,
			76,
			48
		],
		[
			15,
			54,
			24,
			25,
			55,
			25
		],
		[
			23,
			45,
			15,
			25,
			46,
			16
		],
		[
			13,
			145,
			115,
			3,
			146,
			116
		],
		[
			2,
			74,
			46,
			29,
			75,
			47
		],
		[
			42,
			54,
			24,
			1,
			55,
			25
		],
		[
			23,
			45,
			15,
			28,
			46,
			16
		],
		[
			17,
			145,
			115
		],
		[
			10,
			74,
			46,
			23,
			75,
			47
		],
		[
			10,
			54,
			24,
			35,
			55,
			25
		],
		[
			19,
			45,
			15,
			35,
			46,
			16
		],
		[
			17,
			145,
			115,
			1,
			146,
			116
		],
		[
			14,
			74,
			46,
			21,
			75,
			47
		],
		[
			29,
			54,
			24,
			19,
			55,
			25
		],
		[
			11,
			45,
			15,
			46,
			46,
			16
		],
		[
			13,
			145,
			115,
			6,
			146,
			116
		],
		[
			14,
			74,
			46,
			23,
			75,
			47
		],
		[
			44,
			54,
			24,
			7,
			55,
			25
		],
		[
			59,
			46,
			16,
			1,
			47,
			17
		],
		[
			12,
			151,
			121,
			7,
			152,
			122
		],
		[
			12,
			75,
			47,
			26,
			76,
			48
		],
		[
			39,
			54,
			24,
			14,
			55,
			25
		],
		[
			22,
			45,
			15,
			41,
			46,
			16
		],
		[
			6,
			151,
			121,
			14,
			152,
			122
		],
		[
			6,
			75,
			47,
			34,
			76,
			48
		],
		[
			46,
			54,
			24,
			10,
			55,
			25
		],
		[
			2,
			45,
			15,
			64,
			46,
			16
		],
		[
			17,
			152,
			122,
			4,
			153,
			123
		],
		[
			29,
			74,
			46,
			14,
			75,
			47
		],
		[
			49,
			54,
			24,
			10,
			55,
			25
		],
		[
			24,
			45,
			15,
			46,
			46,
			16
		],
		[
			4,
			152,
			122,
			18,
			153,
			123
		],
		[
			13,
			74,
			46,
			32,
			75,
			47
		],
		[
			48,
			54,
			24,
			14,
			55,
			25
		],
		[
			42,
			45,
			15,
			32,
			46,
			16
		],
		[
			20,
			147,
			117,
			4,
			148,
			118
		],
		[
			40,
			75,
			47,
			7,
			76,
			48
		],
		[
			43,
			54,
			24,
			22,
			55,
			25
		],
		[
			10,
			45,
			15,
			67,
			46,
			16
		],
		[
			19,
			148,
			118,
			6,
			149,
			119
		],
		[
			18,
			75,
			47,
			31,
			76,
			48
		],
		[
			34,
			54,
			24,
			34,
			55,
			25
		],
		[
			20,
			45,
			15,
			61,
			46,
			16
		]
	], t = function(e, t) {
		let n = {};
		return n.totalCount = e, n.dataCount = t, n;
	}, n = {}, r = function(t, n) {
		switch (n) {
			case ns.L: return e[(t - 1) * 4 + 0];
			case ns.M: return e[(t - 1) * 4 + 1];
			case ns.Q: return e[(t - 1) * 4 + 2];
			case ns.H: return e[(t - 1) * 4 + 3];
			default: return;
		}
	};
	return n.getRSBlocks = function(e, n) {
		let i = r(e, n);
		if (i === void 0) throw "bad rs block @ typeNumber:" + e + "/errorCorrectionLevel:" + n;
		let a = i.length / 3, o = [];
		for (let e = 0; e < a; e += 1) {
			let n = i[e * 3 + 0], r = i[e * 3 + 1], a = i[e * 3 + 2];
			for (let e = 0; e < n; e += 1) o.push(t(r, a));
		}
		return o;
	}, n;
}(), cs = function() {
	let e = [], t = 0, n = {};
	return n.getBuffer = function() {
		return e;
	}, n.getAt = function(t) {
		let n = Math.floor(t / 8);
		return (e[n] >>> 7 - t % 8 & 1) == 1;
	}, n.put = function(e, t) {
		for (let r = 0; r < t; r += 1) n.putBit((e >>> t - r - 1 & 1) == 1);
	}, n.getLengthInBits = function() {
		return t;
	}, n.putBit = function(n) {
		let r = Math.floor(t / 8);
		e.length <= r && e.push(0), n && (e[r] |= 128 >>> t % 8), t += 1;
	}, n;
}, ls = function(e) {
	let t = ts.MODE_NUMBER, n = e, r = {};
	r.getMode = function() {
		return t;
	}, r.getLength = function(e) {
		return n.length;
	}, r.write = function(e) {
		let t = n, r = 0;
		for (; r + 2 < t.length;) e.put(i(t.substring(r, r + 3)), 10), r += 3;
		r < t.length && (t.length - r == 1 ? e.put(i(t.substring(r, r + 1)), 4) : t.length - r == 2 && e.put(i(t.substring(r, r + 2)), 7));
	};
	let i = function(e) {
		let t = 0;
		for (let n = 0; n < e.length; n += 1) t = t * 10 + a(e.charAt(n));
		return t;
	}, a = function(e) {
		if ("0" <= e && e <= "9") return e.charCodeAt(0) - 48;
		throw "illegal char :" + e;
	};
	return r;
}, us = function(e) {
	let t = ts.MODE_ALPHA_NUM, n = e, r = {};
	r.getMode = function() {
		return t;
	}, r.getLength = function(e) {
		return n.length;
	}, r.write = function(e) {
		let t = n, r = 0;
		for (; r + 1 < t.length;) e.put(i(t.charAt(r)) * 45 + i(t.charAt(r + 1)), 11), r += 2;
		r < t.length && e.put(i(t.charAt(r)), 6);
	};
	let i = function(e) {
		if ("0" <= e && e <= "9") return e.charCodeAt(0) - 48;
		if ("A" <= e && e <= "Z") return e.charCodeAt(0) - 65 + 10;
		switch (e) {
			case " ": return 36;
			case "$": return 37;
			case "%": return 38;
			case "*": return 39;
			case "+": return 40;
			case "-": return 41;
			case ".": return 42;
			case "/": return 43;
			case ":": return 44;
			default: throw "illegal char :" + e;
		}
	};
	return r;
}, ds = function(e) {
	let t = ts.MODE_8BIT_BYTE, n = es.stringToBytes(e), r = {};
	return r.getMode = function() {
		return t;
	}, r.getLength = function(e) {
		return n.length;
	}, r.write = function(e) {
		for (let t = 0; t < n.length; t += 1) e.put(n[t], 8);
	}, r;
}, fs = function(e) {
	let t = ts.MODE_KANJI, n = es.stringToBytes;
	(function(e, t) {
		let r = n(e);
		if (r.length != 2 || (r[0] << 8 | r[1]) != t) throw "sjis not supported.";
	})("友", 38726);
	let r = n(e), i = {};
	return i.getMode = function() {
		return t;
	}, i.getLength = function(e) {
		return ~~(r.length / 2);
	}, i.write = function(e) {
		let t = r, n = 0;
		for (; n + 1 < t.length;) {
			let r = (255 & t[n]) << 8 | 255 & t[n + 1];
			if (33088 <= r && r <= 40956) r -= 33088;
			else if (57408 <= r && r <= 60351) r -= 49472;
			else throw "illegal char at " + (n + 1) + "/" + r;
			r = (r >>> 8 & 255) * 192 + (r & 255), e.put(r, 13), n += 2;
		}
		if (n < t.length) throw "illegal char at " + (n + 1);
	}, i;
}, ps = function() {
	let e = [], t = {};
	return t.writeByte = function(t) {
		e.push(t & 255);
	}, t.writeShort = function(e) {
		t.writeByte(e), t.writeByte(e >>> 8);
	}, t.writeBytes = function(e, n, r) {
		n ||= 0, r ||= e.length;
		for (let i = 0; i < r; i += 1) t.writeByte(e[i + n]);
	}, t.writeString = function(e) {
		for (let n = 0; n < e.length; n += 1) t.writeByte(e.charCodeAt(n));
	}, t.toByteArray = function() {
		return e;
	}, t.toString = function() {
		let t = "";
		t += "[";
		for (let n = 0; n < e.length; n += 1) n > 0 && (t += ","), t += e[n];
		return t += "]", t;
	}, t;
}, ms = function() {
	let e = 0, t = 0, n = 0, r = "", i = {}, a = function(e) {
		r += String.fromCharCode(o(e & 63));
	}, o = function(e) {
		if (e < 0) throw "n:" + e;
		if (e < 26) return 65 + e;
		if (e < 52) return 97 + (e - 26);
		if (e < 62) return 48 + (e - 52);
		if (e == 62) return 43;
		if (e == 63) return 47;
		throw "n:" + e;
	};
	return i.writeByte = function(r) {
		for (e = e << 8 | r & 255, t += 8, n += 1; t >= 6;) a(e >>> t - 6), t -= 6;
	}, i.flush = function() {
		if (t > 0 && (a(e << 6 - t), e = 0, t = 0), n % 3 != 0) {
			let e = 3 - n % 3;
			for (let t = 0; t < e; t += 1) r += "=";
		}
	}, i.toString = function() {
		return r;
	}, i;
}, hs = function(e) {
	let t = e, n = 0, r = 0, i = 0, a = {};
	a.read = function() {
		for (; i < 8;) {
			if (n >= t.length) {
				if (i == 0) return -1;
				throw "unexpected end of file./" + i;
			}
			let e = t.charAt(n);
			if (n += 1, e == "=") return i = 0, -1;
			e.match(/^\s$/) || (r = r << 6 | o(e.charCodeAt(0)), i += 6);
		}
		let e = r >>> i - 8 & 255;
		return i -= 8, e;
	};
	let o = function(e) {
		if (65 <= e && e <= 90) return e - 65;
		if (97 <= e && e <= 122) return e - 97 + 26;
		if (48 <= e && e <= 57) return e - 48 + 52;
		if (e == 43) return 62;
		if (e == 47) return 63;
		throw "c:" + e;
	};
	return a;
}, gs = function(e, t) {
	let n = e, r = t, i = Array(e * t), a = {};
	a.setPixel = function(e, t, r) {
		i[t * n + e] = r;
	}, a.write = function(e) {
		e.writeString("GIF87a"), e.writeShort(n), e.writeShort(r), e.writeByte(128), e.writeByte(0), e.writeByte(0), e.writeByte(0), e.writeByte(0), e.writeByte(0), e.writeByte(255), e.writeByte(255), e.writeByte(255), e.writeString(","), e.writeShort(0), e.writeShort(0), e.writeShort(n), e.writeShort(r), e.writeByte(0);
		let t = s(2);
		e.writeByte(2);
		let i = 0;
		for (; t.length - i > 255;) e.writeByte(255), e.writeBytes(t, i, 255), i += 255;
		e.writeByte(t.length - i), e.writeBytes(t, i, t.length - i), e.writeByte(0), e.writeString(";");
	};
	let o = function(e) {
		let t = e, n = 0, r = 0, i = {};
		return i.write = function(e, i) {
			if (e >>> i) throw "length over";
			for (; n + i >= 8;) t.writeByte(255 & (e << n | r)), i -= 8 - n, e >>>= 8 - n, r = 0, n = 0;
			r = e << n | r, n += i;
		}, i.flush = function() {
			n > 0 && t.writeByte(r);
		}, i;
	}, s = function(e) {
		let t = 1 << e, n = (1 << e) + 1, r = e + 1, a = c();
		for (let e = 0; e < t; e += 1) a.add(String.fromCharCode(e));
		a.add(String.fromCharCode(t)), a.add(String.fromCharCode(n));
		let s = ps(), l = o(s);
		l.write(t, r);
		let u = 0, d = String.fromCharCode(i[u]);
		for (u += 1; u < i.length;) {
			let e = String.fromCharCode(i[u]);
			u += 1, a.contains(d + e) ? d += e : (l.write(a.indexOf(d), r), a.size() < 4095 && (a.size() == 1 << r && (r += 1), a.add(d + e)), d = e);
		}
		return l.write(a.indexOf(d), r), l.write(n, r), l.flush(), s.toByteArray();
	}, c = function() {
		let e = {}, t = 0, n = {};
		return n.add = function(r) {
			if (n.contains(r)) throw "dup key:" + r;
			e[r] = t, t += 1;
		}, n.size = function() {
			return t;
		}, n.indexOf = function(t) {
			return e[t];
		}, n.contains = function(t) {
			return e[t] !== void 0;
		}, n;
	};
	return a;
}, _s = function(e, t, n) {
	let r = gs(e, t);
	for (let i = 0; i < t; i += 1) for (let t = 0; t < e; t += 1) r.setPixel(t, i, n(t, i));
	let i = ps();
	r.write(i);
	let a = ms(), o = i.toByteArray();
	for (let e = 0; e < o.length; e += 1) a.writeByte(o[e]);
	return a.flush(), "data:image/gif;base64," + a;
};
es.stringToBytes;
// src/QRCode.vue?vue&type=script&setup=true&lang.ts
var vs = { class: "public-qr" }, ys = ["aria-label", "viewBox"], bs = ["width", "height"], xs = ["d"], Ss = ["href"], Cs = /* @__PURE__ */ Kn({
	__name: "QRCode",
	props: {
		url: {},
		label: {}
	},
	setup(e) {
		let t = e, n = $(() => {
			let e = es(0, "M");
			e.addData(t.url), e.make();
			let n = e.getModuleCount();
			return Array.from({ length: n * n }, (t, r) => e.isDark(Math.floor(r / n), r % n));
		}), r = $(() => Math.sqrt(n.value.length));
		return (t, i) => (Y(), X("figure", vs, [(Y(), X("svg", {
			"aria-label": e.label,
			role: "img",
			viewBox: `-4 -4 ${r.value + 8} ${r.value + 8}`,
			"shape-rendering": "crispEdges"
		}, [Z("rect", {
			x: -4,
			y: -4,
			width: r.value + 8,
			height: r.value + 8,
			fill: "white"
		}, null, 8, bs), Z("path", {
			d: n.value.flatMap((e, t) => e ? [`M${t % r.value} ${Math.floor(t / r.value)}h1v1h-1z`] : []).join(""),
			fill: "black"
		}, null, 8, xs)], 8, ys)), Z("figcaption", null, [
			Si(z(e.label), 1),
			i[0] ||= Z("br", null, null, -1),
			Z("a", { href: e.url }, z(e.url), 9, Ss)
		])]));
	}
});
// src/linkTools.ts
async function ws(e, t = document.body) {
	if (navigator.clipboard) try {
		return await navigator.clipboard.writeText(e), !0;
	} catch {}
	let n = document.activeElement, r = document.createElement("textarea");
	r.value = e, r.readOnly = !0, r.className = "copy-field", t.appendChild(r);
	try {
		return r.focus({ preventScroll: !0 }), document.activeElement === r && (r.select(), document.execCommand("copy"));
	} catch {
		return !1;
	} finally {
		r.remove(), n instanceof HTMLElement && n.isConnected && n.focus({ preventScroll: !0 });
	}
}
function Ts(e, t) {
	let n = t.replaceAll("\\", "\\\\").replaceAll("[", "\\[").replaceAll("]", "\\]"), r = e.replaceAll("&", "&amp;").replaceAll("\"", "&quot;").replaceAll("<", "&lt;").replaceAll(">", "&gt;"), i = t.replaceAll("&", "&amp;").replaceAll("\"", "&quot;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
	return {
		url: e,
		markdown: `![${n}](${e})`,
		html: `<img src="${r}" alt="${i}">`,
		bbcode: `[img]${e}[/img]`
	};
}
// src/PublicCatalog.vue?vue&type=script&setup=true&lang.ts
var Es = { class: "public-catalog-hero" }, Ds = {
	key: 0,
	class: "public-wordmark",
	href: "/",
	"aria-label": "GFS"
}, Os = { key: 1 }, ks = { key: 0 }, As = [
	"aria-label",
	"placeholder",
	"disabled"
], js = ["aria-label", "disabled"], Ms = {
	key: 0,
	class: "button button-primary public-login-link",
	href: "#login-view"
}, Ns = { key: 0 }, Ps = {
	class: "public-back",
	href: "/"
}, Fs = {
	key: 0,
	role: "status"
}, Is = {
	class: "status-line error",
	role: "alert"
}, Ls = {
	key: 1,
	class: "public-detail"
}, Rs = {
	class: "public-back",
	href: "/"
}, zs = { class: "public-detail-main" }, Bs = { class: "public-tags" }, Vs = { class: "detail-actions" }, Hs = ["href"], Us = { class: "public-facts" }, Ws = { class: "public-link-tools" }, Gs = ["onClick"], Ks = { key: 0 }, qs = ["aria-label"], Js = ["onClick"], Ys = { key: 0 }, Xs = {
	key: 1,
	role: "alert"
}, Zs = {
	key: 2,
	class: "catalog-layout"
}, Qs = ["aria-label"], $s = [
	"aria-pressed",
	"disabled",
	"onClick"
], ec = {
	viewBox: "0 0 24 24",
	"aria-hidden": "true"
}, tc = ["d"], nc = {
	id: "public-results",
	tabindex: "-1"
}, rc = { class: "catalog-toolbar" }, ic = { key: 0 }, ac = ["disabled", "aria-label"], oc = { value: "latest" }, sc = { value: "views" }, cc = { value: "downloads" }, lc = ["aria-label"], uc = [
	"aria-label",
	"title",
	"aria-pressed",
	"disabled",
	"onClick"
], dc = {
	viewBox: "0 0 24 24",
	"aria-hidden": "true"
}, fc = ["d"], pc = { class: "catalog-filters" }, mc = { key: 0 }, hc = [
	"aria-label",
	"placeholder",
	"disabled"
], gc = [
	"aria-label",
	"placeholder",
	"disabled"
], _c = ["disabled"], vc = ["disabled"], yc = {
	key: 0,
	class: "status-line"
}, bc = {
	key: 1,
	class: "status-line error",
	role: "alert"
}, xc = {
	key: 2,
	class: "status-line",
	role: "status"
}, Sc = {
	key: 3,
	class: "status-line error",
	role: "alert"
}, Cc = {
	key: 4,
	class: "public-empty",
	role: "status"
}, wc = { key: 0 }, Tc = ["href", "title"], Ec = ["data-type"], Dc = {
	viewBox: "0 0 24 24",
	"aria-hidden": "true"
}, Oc = ["d"], kc = {
	key: 2,
	class: "public-filename"
}, Ac = {
	key: 3,
	class: "public-item-tags"
}, jc = { key: 4 }, Mc = ["disabled"], Nc = /* @__PURE__ */ Kn({
	__name: "PublicCatalog",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(""), r = /* @__PURE__ */ G(""), i = /* @__PURE__ */ G(""), a = /* @__PURE__ */ G(""), o = /* @__PURE__ */ G("latest"), s = /* @__PURE__ */ G("card"), c = [
			"list",
			"card",
			"gallery"
		], l = [
			"",
			"image",
			"file",
			"text"
		], u = [
			"M3 3h18v18H3zM3 9h18M10 9v12",
			"M3 4h18v16H3zM3 16l6-6 5 5 3-3 4 4M16 8h1",
			"M6 2h8l5 5v15H6zM14 2v6h5",
			"M4 5h16M4 11h16M4 17h10"
		], d = /* @__PURE__ */ G(!1), f = /* @__PURE__ */ G(!1), p = /* @__PURE__ */ G(!1), m = /* @__PURE__ */ G(!1), h = /* @__PURE__ */ G([]), g = /* @__PURE__ */ G(null), _ = /* @__PURE__ */ G(null), v = /^\/r\/([A-Za-z0-9_-]{43})$/.exec(location.pathname)?.[1] ?? "", y = /* @__PURE__ */ G(""), b = $(() => _.value ? new URL(_.value.detail_path, location.origin).toString() : ""), x = /* @__PURE__ */ G(!!v), S = $(() => go.value === "catalog"), C = $(() => !!v || x.value || S.value);
		En(S, (e) => {
			e ? A() : (T++, f.value = !1);
		});
		let w = {
			limit: "24",
			sort: "latest"
		}, T = 0, E = $(() => t.value === "en" ? {
			view: "View",
			list: "List",
			card: "Cards",
			gallery: "Image gallery",
			previewFailed: "Image preview unavailable.",
			galleryHint: "Gallery uses the image filter. Original-image requests count towards downloads and traffic.",
			copied: "Copied",
			copyFailed: "Copy failed",
			url: "URL",
			detailUrl: "Copy detail link",
			rawUrl: "Copy original link",
			qr: "Detail link QR code",
			filename: "Filename",
			tags: "Tags",
			markdown: "Markdown",
			html: "HTML",
			bbcode: "BBCode",
			title: "Public files",
			all: "All resources",
			filters: "More filters",
			first: "No public files yet",
			hint: "Files will appear here when published.",
			search: "Search name, title, description, tags or publisher",
			tag: "Filter by tag",
			filterPublisher: "Exact publisher name",
			allTypes: "All types",
			file: "Files",
			image: "Images",
			text: "Text",
			type: "Resource type",
			reset: "Reset filters",
			invalid: "Check the filter text and length.",
			submit: "Search",
			more: "Load more",
			latest: "Latest",
			views: "Most viewed",
			downloads: "Most downloaded",
			loading: "Loading public resources...",
			error: "Public resources are unavailable.",
			empty: "No matching publications.",
			detailTitle: "Resource details",
			detailError: "This resource is unavailable.",
			retry: "Retry",
			size: "Size",
			viewCount: "Views",
			downloadCount: "Downloads",
			publisher: "Published by",
			download: "Download",
			back: "Back to public resources",
			viewsLabel: "views",
			downloadsLabel: "downloads"
		} : {
			view: "视图",
			list: "列表",
			card: "卡片",
			gallery: "图片画廊",
			previewFailed: "图片预览不可用。",
			galleryHint: "画廊使用图片筛选；原图请求计入下载和流量。",
			copied: "已复制",
			copyFailed: "复制失败",
			url: "原图 URL",
			detailUrl: "复制详情链接",
			rawUrl: "复制原图链接",
			qr: "详情链接二维码",
			filename: "文件名",
			tags: "标签",
			markdown: "Markdown",
			html: "HTML",
			bbcode: "BBCode",
			title: "公开资源",
			all: "全部资源",
			filters: "更多筛选",
			first: "还没有公开资源",
			hint: "文件发布后会在这里显示。",
			search: "搜索文件名、标题、描述、标签或发布者",
			tag: "按标签筛选",
			filterPublisher: "精确发布者名称",
			allTypes: "全部类型",
			file: "普通文件",
			image: "图片",
			text: "文本",
			type: "资源类型",
			reset: "重置筛选",
			invalid: "请检查筛选文本及长度。",
			submit: "搜索",
			more: "加载更多",
			latest: "最新发布",
			views: "最多浏览",
			downloads: "最多下载",
			loading: "正在加载公开资源...",
			error: "暂时无法读取公开资源。",
			empty: "没有匹配的公开资源。",
			detailTitle: "资源详情",
			detailError: "暂时无法读取此资源。",
			retry: "重试",
			size: "大小",
			viewCount: "浏览量",
			downloadCount: "下载量",
			publisher: "发布者",
			download: "下载",
			back: "返回公开资源",
			viewsLabel: "次浏览",
			downloadsLabel: "次下载"
		});
		function ee(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function D(e) {
			x.value = e.detail?.public === !0, C.value || (T++, f.value = !1), x.value && h.value.length === 0 && !_.value && A();
		}
		function O(e) {
			let n = new Date(e);
			return Number.isNaN(n.getTime()) ? "" : new Intl.DateTimeFormat(t.value, { dateStyle: "medium" }).format(n);
		}
		async function k(e) {
			if (!_.value) return;
			let t = Ts(new URL(_.value.raw_path, location.origin).toString(), _.value.name);
			y.value = await ws(t[e]) ? e : "failed";
		}
		async function te(e) {
			_.value && (y.value = await ws(new URL(e === "detailUrl" ? _.value.detail_path : _.value.raw_path, location.origin).toString()) ? e : "failed");
		}
		async function A(e = !0, t = s.value) {
			if (f.value || !e && !g.value) return;
			let c = { ...w };
			if (e && !v) {
				c = {
					limit: "24",
					sort: o.value
				};
				for (let [e, o] of Object.entries({
					q: n.value,
					tag: r.value,
					type: t === "gallery" ? "image" : i.value,
					publisher: a.value
				})) o.trim() && (c[e] = o.trim());
			}
			!e && g.value && (c.cursor = g.value);
			let l = "";
			try {
				l = Bo(c);
			} catch {
				m.value = !0;
				return;
			}
			e && (s.value = t, t === "gallery" && (i.value = "image"), d.value = !!(c.q || c.tag || c.publisher || c.type), w = c, h.value = [], g.value = null);
			let u = ++T;
			f.value = !0, p.value = !1, m.value = !1;
			try {
				if (v) {
					let e = await fetch(`/api/v1/publications/${encodeURIComponent(v)}`, {
						credentials: "omit",
						headers: { Accept: "application/json" }
					});
					if (e.status !== 200 || e.headers.get("Content-Type")?.split(";", 1)[0].trim().toLowerCase() !== "application/json") throw Error("detail request failed");
					let t = Lo(await e.json());
					if (t.public_id !== v) throw Error("wrong detail target");
					u === T && (_.value = t);
					return;
				}
				let t = await fetch(`/api/v1/publications?${l}`, {
					credentials: "omit",
					headers: { Accept: "application/json" }
				});
				if (t.status !== 200 || t.headers.get("Content-Type")?.split(";", 1)[0].trim().toLowerCase() !== "application/json") throw Error("list request failed");
				let n = Ro(await t.json());
				if (u !== T) return;
				h.value = e ? n.publications : h.value.concat(n.publications), g.value = n.next_cursor;
			} catch {
				if (u !== T) return;
				_.value = null, p.value = !0;
			} finally {
				u === T && (f.value = !1);
			}
		}
		function j(e) {
			if (!f.value) {
				if (e === "gallery" && (w.type !== "image" || p.value && !h.value.length)) return void A(!0, e);
				s.value = e, e === "gallery" && (i.value = "image");
			}
		}
		function ne() {
			n.value = "", r.value = "", i.value = "", a.value = "", o.value = "latest", s.value === "gallery" && (s.value = "card"), A();
		}
		return nr(() => {
			window.addEventListener("gfs:locale", ee), window.addEventListener("gfs:session", D), C.value && A();
		}), rr(() => {
			T++, window.removeEventListener("gfs:locale", ee), window.removeEventListener("gfs:session", D);
		}), (e, x) => (Y(), pi(zn, {
			to: "#catalog-app",
			disabled: !S.value
		}, [C.value ? (Y(), pi(or(S.value ? "section" : "main"), {
			key: 0,
			class: "public-catalog"
		}, {
			default: bn(() => [Z("header", Es, [S.value ? Q("", !0) : (Y(), X("a", Ds, "GFS")), zt(v) ? (Y(), X("div", Os, [Z("h1", null, z(_.value?.title || _.value?.name || E.value.detailTitle), 1), _.value?.description ? (Y(), X("p", ks, z(_.value.description), 1)) : Q("", !0)])) : (Y(), X(J, { key: 2 }, [Z("form", {
				class: "public-search",
				id: "public-search",
				role: "search",
				onSubmit: x[1] ||= Za((e) => A(!0), ["prevent"])
			}, [K(Z("input", {
				id: "public-query",
				"onUpdate:modelValue": x[0] ||= (e) => n.value = e,
				type: "search",
				"aria-label": E.value.search,
				placeholder: E.value.search,
				maxlength: "510",
				disabled: f.value
			}, null, 8, As), [[Va, n.value]]), Z("button", {
				type: "submit",
				"aria-label": E.value.submit,
				disabled: f.value
			}, [...x[9] ||= [Z("svg", {
				viewBox: "0 0 24 24",
				"aria-hidden": "true"
			}, [Z("circle", {
				cx: "10",
				cy: "10",
				r: "7"
			}), Z("path", { d: "m15 15 6 6" })], -1)]], 8, js)], 32), S.value ? Q("", !0) : (Y(), X("a", Ms, z(t.value === "en" ? "Manage files" : "管理文件"), 1))], 64))]), zt(v) && !_.value ? (Y(), X("section", Ns, [Z("a", Ps, z(E.value.back), 1), f.value ? (Y(), X("p", Fs, z(E.value.loading), 1)) : p.value ? (Y(), X(J, { key: 1 }, [Z("p", Is, z(E.value.detailError), 1), Z("button", {
				type: "button",
				class: "button button-secondary",
				onClick: x[2] ||= (e) => A()
			}, z(E.value.retry), 1)], 64)) : Q("", !0)])) : _.value ? (Y(), X("article", Ls, [
				Z("a", Rs, z(E.value.back), 1),
				Z("div", zs, [
					Z("p", null, [
						Si(z(E.value.publisher) + " ", 1),
						Z("strong", null, z(_.value.publisher), 1),
						Si(" · " + z(O(_.value.published_at)), 1)
					]),
					Z("code", null, z(_.value.name), 1),
					_.value.type === "image" ? (Y(), pi($o, {
						key: _.value.raw_path,
						src: _.value.raw_path,
						name: _.value.name,
						unavailable: E.value.previewFailed
					}, null, 8, [
						"src",
						"name",
						"unavailable"
					])) : Q("", !0),
					Z("div", Bs, [(Y(!0), X(J, null, q(_.value.tags, (e) => (Y(), X("span", { key: e }, z(e), 1))), 128))])
				]),
				Z("div", Vs, [
					Z("a", {
						class: "button button-primary public-download",
						href: _.value.raw_path
					}, z(E.value.download), 9, Hs),
					Z("dl", Us, [
						Z("div", null, [Z("dt", null, z(E.value.size), 1), Z("dd", null, z(zt(Yo)(_.value.size_bytes, t.value)), 1)]),
						Z("div", null, [Z("dt", null, z(E.value.viewCount), 1), Z("dd", null, z(_.value.view_count) + " " + z(E.value.viewsLabel), 1)]),
						Z("div", null, [Z("dt", null, z(E.value.downloadCount), 1), Z("dd", null, z(_.value.download_count) + " " + z(E.value.downloadsLabel), 1)])
					]),
					Z("div", Ws, [(Y(), X(J, null, q(["detailUrl", "rawUrl"], (e) => Z("button", {
						key: e,
						class: "button button-quiet",
						type: "button",
						onClick: (t) => te(e)
					}, [Si(z(E.value[e]), 1), y.value === e ? (Y(), X("span", Ks, " · " + z(E.value.copied), 1)) : Q("", !0)], 8, Gs)), 64))]),
					_.value.type === "image" ? (Y(), X("div", {
						key: 0,
						class: "public-link-tools",
						"aria-label": E.value.url
					}, [(Y(), X(J, null, q([
						"markdown",
						"html",
						"bbcode"
					], (e) => Z("button", {
						key: e,
						class: "button button-quiet",
						type: "button",
						onClick: (t) => k(e)
					}, [Si(z(E.value[e]), 1), y.value === e ? (Y(), X("span", Ys, " · " + z(E.value.copied), 1)) : Q("", !0)], 8, Js)), 64))], 8, qs)) : Q("", !0),
					Z("details", null, [Z("summary", null, z(E.value.qr), 1), vi(Cs, {
						url: b.value,
						label: E.value.qr
					}, null, 8, ["url", "label"])]),
					y.value === "failed" ? (Y(), X("span", Xs, z(E.value.copyFailed), 1)) : Q("", !0)
				])
			])) : (Y(), X("div", Zs, [Z("nav", {
				class: "catalog-nav",
				"aria-label": E.value.type
			}, [Z("p", null, z(E.value.title), 1), (Y(), X(J, null, q(l, (e, t) => Z("button", {
				key: e,
				type: "button",
				"aria-pressed": i.value === e,
				disabled: f.value,
				onClick: (t) => {
					i.value = e, A(!0, s.value === "gallery" && e !== "image" ? "card" : s.value);
				}
			}, [(Y(), X("svg", ec, [Z("path", { d: u[t] }, null, 8, tc)])), Si(z(e ? E.value[e] : E.value.all), 1)], 8, $s)), 64))], 8, Qs), Z("section", nc, [
				Z("div", rc, [
					Z("h1", null, [Si(z(i.value ? E.value[i.value] : E.value.all) + " ", 1), h.value.length ? (Y(), X("small", ic, z(h.value.length) + z(g.value ? "+" : "") + " " + z(t.value === "en" ? "items" : "项"), 1)) : Q("", !0)]),
					K(Z("select", {
						id: "public-sort",
						"onUpdate:modelValue": x[3] ||= (e) => o.value = e,
						disabled: f.value,
						"aria-label": t.value === "en" ? "Sort publications" : "公开资源排序",
						onChange: x[4] ||= (e) => A()
					}, [
						Z("option", oc, z(E.value.latest), 1),
						Z("option", sc, z(E.value.views), 1),
						Z("option", cc, z(E.value.downloads), 1)
					], 40, ac), [[Wa, o.value]]),
					Z("div", {
						class: "resource-views",
						role: "group",
						"aria-label": E.value.view
					}, [(Y(), X(J, null, q(c, (e) => Z("button", {
						key: e,
						class: "button button-quiet",
						type: "button",
						"aria-label": E.value[e],
						title: E.value[e],
						"aria-pressed": s.value === e,
						disabled: f.value,
						onClick: (t) => j(e)
					}, [(Y(), X("svg", dc, [Z("path", { d: e === "gallery" ? u[1] : e === "list" ? "M3 6h2m3 0h13M3 12h2m3 0h13M3 18h2m3 0h13" : "M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z" }, null, 8, fc)]))], 8, uc)), 64))], 8, lc)
				]),
				Z("div", pc, [Z("details", null, [Z("summary", null, [Si(z(E.value.filters) + " ", 1), r.value || a.value ? (Y(), X("span", mc, "· " + z([r.value, a.value].filter(Boolean).join(" · ")), 1)) : Q("", !0)]), Z("div", null, [
					K(Z("input", {
						id: "public-tag",
						"onUpdate:modelValue": x[5] ||= (e) => r.value = e,
						form: "public-search",
						type: "search",
						"aria-label": E.value.tag,
						placeholder: E.value.tag,
						maxlength: "510",
						disabled: f.value
					}, null, 8, hc), [[Va, r.value]]),
					K(Z("input", {
						id: "public-publisher",
						"onUpdate:modelValue": x[6] ||= (e) => a.value = e,
						form: "public-search",
						type: "search",
						"aria-label": E.value.filterPublisher,
						placeholder: E.value.filterPublisher,
						maxlength: "382",
						disabled: f.value
					}, null, 8, gc), [[Va, a.value]]),
					Z("button", {
						class: "button button-primary",
						form: "public-search",
						type: "submit",
						disabled: f.value
					}, z(E.value.submit), 9, _c)
				])]), d.value || n.value || a.value || r.value || o.value !== "latest" ? (Y(), X("button", {
					key: 0,
					class: "button button-quiet public-reset",
					type: "button",
					disabled: f.value,
					onClick: ne
				}, z(E.value.reset), 9, vc)) : Q("", !0)]),
				s.value === "gallery" ? (Y(), X("p", yc, z(E.value.galleryHint), 1)) : Q("", !0),
				m.value ? (Y(), X("p", bc, z(E.value.invalid), 1)) : Q("", !0),
				f.value ? (Y(), X("p", xc, z(E.value.loading), 1)) : p.value ? (Y(), X("p", Sc, [Si(z(E.value.error) + " ", 1), g.value ? Q("", !0) : (Y(), X("button", {
					key: 0,
					class: "button button-secondary",
					onClick: x[7] ||= (e) => A()
				}, z(E.value.retry), 1))])) : Q("", !0),
				!f.value && !m.value && !p.value && h.value.length === 0 ? (Y(), X("div", Cc, [
					x[10] ||= Z("span", {
						class: "folder-icon",
						"aria-hidden": "true"
					}, null, -1),
					Z("h2", null, z(d.value ? E.value.empty : E.value.first), 1),
					d.value ? Q("", !0) : (Y(), X("p", wc, z(E.value.hint), 1))
				])) : Q("", !0),
				h.value.length ? (Y(), X("ul", {
					key: 5,
					class: le(["public-grid", `public-${s.value}`]),
					"aria-live": "polite"
				}, [(Y(!0), X(J, null, q(h.value, (e) => (Y(), X("li", { key: e.public_id }, [Z("a", {
					href: e.detail_path,
					target: "_blank",
					rel: "noopener noreferrer",
					title: t.value === "en" ? "Open details in a new tab" : "在新标签页查看详情"
				}, [
					s.value === "gallery" && e.type === "image" ? (Y(), pi($o, {
						key: e.raw_path,
						src: e.raw_path,
						name: e.name,
						unavailable: E.value.previewFailed
					}, null, 8, [
						"src",
						"name",
						"unavailable"
					])) : (Y(), X("span", {
						key: 1,
						class: "file-art",
						"data-type": e.type
					}, [(Y(), X("svg", Dc, [Z("path", { d: u[l.indexOf(e.type)] }, null, 8, Oc)])), Si(z(E.value[e.type]), 1)], 8, Ec)),
					Z("h2", null, z(e.title || e.name), 1),
					e.title ? (Y(), X("p", kc, z(E.value.filename) + ": " + z(e.name), 1)) : Q("", !0),
					e.tags.length ? (Y(), X("p", Ac, z(E.value.tags) + ": " + z(e.tags.join(" · ")), 1)) : Q("", !0),
					e.description ? (Y(), X("p", jc, z(e.description), 1)) : Q("", !0),
					Z("footer", null, [Z("span", null, z(e.publisher), 1), Z("span", null, z(zt(Yo)(e.size_bytes, t.value)), 1)])
				], 8, Tc)]))), 128))], 2)) : Q("", !0),
				g.value ? (Y(), X("button", {
					key: 6,
					class: "button button-secondary public-more",
					type: "button",
					disabled: f.value,
					onClick: x[8] ||= (e) => A(!1)
				}, z(E.value.more), 9, Mc)) : Q("", !0)
			])]))]),
			_: 1
		})) : Q("", !0)], 8, ["disabled"]));
	}
});
// src/resources.ts
function Pc(e, t) {
	let n = new Map(e.map((e) => [e.id, e]));
	return e.flatMap((r) => {
		let i = [], a = r;
		for (; a && a.id !== t && i.length < e.length;) {
			if (a.parent_id === null) return [{
				id: r.id,
				path: "/" + i.reverse().join("/")
			}];
			i.push(a.name), a = n.get(a.parent_id);
		}
		return [];
	});
}
function Fc(e, t) {
	return t.action === "recycle" ? e.state === "recycled" : e.state === "active" ? t.action === "move" ? e.folder_id === t.folder_id : t.tag_ids.every((n) => e.tag_ids.includes(n) === (t.action === "add_tags")) : !1;
}
async function Ic(e, t, n, r, i) {
	if (!e.length || e.length > 100 || new Set(e.map((e) => e.id)).size !== e.length || e.some((e) => !zc(e.id))) throw Error("invalid batch targets");
	if (![
		"move",
		"recycle",
		"add_tags",
		"remove_tags"
	].includes(t.action) || (t.action === "move" ? !zc(t.folder_id) : t.action !== "recycle" && (!t.tag_ids.length || t.tag_ids.length > 100 || t.tag_ids.some((e, n) => !zc(e) || n > 0 && e <= t.tag_ids[n - 1])))) throw Error("invalid batch action");
	let a = e.map(({ id: e, name: t }) => ({
		id: e,
		name: t,
		state: "not_run",
		code: ""
	}));
	for (let e of a) {
		if (!r()) break;
		try {
			let i = t.action === "recycle" ? await n.recycle(e.id) : await n.patchResource(e.id, t);
			if (!r()) break;
			if (t.action !== "recycle") try {
				if (e.resource = Jc(i, e.id, "active"), !Fc(e.resource, t)) throw Error("unapplied patch");
			} catch {
				throw {
					status: 200,
					code: "response_contract_mismatch"
				};
			}
			e.state = "success";
		} catch (i) {
			if (!r()) break;
			let a = Lc(i), o = typeof a?.status == "number" ? a.status : 0;
			if (e.code = typeof a?.code == "string" ? a.code : "", e.code !== "resource_mutation_busy" && (o === 0 || o >= 500 || e.code === "response_contract_mismatch")) {
				e.state = "uncertain";
				try {
					let i = Jc(await n.getResource(e.id), e.id);
					if (!r()) break;
					Fc(i, t) && (e.resource = i, e.state = "success", e.code = "");
				} catch {}
			} else e.state = "failed";
		}
		if (!r() || (i(a.map((e) => ({ ...e }))), e.state === "uncertain" || [
			"unauthenticated",
			"resource_mutation_busy",
			"rate_limited"
		].includes(e.code))) break;
	}
	return a;
}
function Lc(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function Rc(e, t) {
	let n = Object.keys(e).sort(), r = [...t].sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function zc(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function Bc(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function Vc(e, t) {
	return typeof e == "string" && [...e].length <= t && !/\p{Cc}/u.test(e);
}
function Hc(e) {
	return Vc(e, 1024) && e.length > 0 && e.trim() === e && !/[\\/]/.test(e) && new TextEncoder().encode(e).length <= 1024;
}
function Uc(e, t) {
	return Vc(e, 255) && e.length > 0 && e.trim() === e && (t || !/[\\/]/.test(e));
}
function Wc(e, t) {
	let n = new TextEncoder().encode(e), r = new TextEncoder().encode(t);
	for (let e = 0; e < Math.min(n.length, r.length); e++) if (n[e] !== r[e]) return n[e] - r[e];
	return n.length - r.length;
}
function Gc(e, t) {
	let n = Lc(e), r = [
		"id",
		"folder_id",
		"name",
		"title",
		"description",
		"tag_ids",
		"type",
		"state",
		"size_bytes",
		"created_at",
		"updated_at"
	], i = n?.tag_ids;
	if (!n || !Rc(n, r) || !zc(n.id) || !zc(n.folder_id) || !Hc(n.name) || !Vc(n.title, 255) || !Vc(n.description, 4096) || !Array.isArray(i) || i.length > 100 || i.some((e, t) => !zc(e) || t > 0 && Number(e) <= Number(i[t - 1])) || n.type !== "file" && n.type !== "text" || n.state !== "active" && n.state !== "recycled" || t !== void 0 && n.state !== t || !Number.isSafeInteger(n.size_bytes) || Number(n.size_bytes) < 0 || !Bc(n.created_at) || !Bc(n.updated_at)) throw Error("invalid resource response");
	return n;
}
function Kc(e) {
	let t = Lc(e);
	if (!t || !Rc(t, [
		"id",
		"parent_id",
		"name",
		"created_at",
		"updated_at"
	]) || !zc(t.id) || !(t.parent_id === null && t.name === null || zc(t.parent_id) && Uc(t.name, !1)) || !Bc(t.created_at) || !Bc(t.updated_at)) throw Error("invalid folder response");
	return t;
}
function qc(e) {
	let t = Lc(e);
	if (!t || !Rc(t, [
		"id",
		"name",
		"created_at",
		"updated_at"
	]) || !zc(t.id) || !Uc(t.name, !0) || !Bc(t.created_at) || !Bc(t.updated_at)) throw Error("invalid tag response");
	return t;
}
function Jc(e, t, n) {
	let r = Lc(e);
	if (!zc(t) || !r || !Rc(r, ["resource"])) throw Error("invalid resource response");
	let i = Gc(r.resource, n);
	if (i.id !== t) throw Error("invalid resource response");
	return i;
}
function Yc(e, t) {
	let n = Lc(e);
	if (!n || !Rc(n, [
		"resources",
		"has_more",
		"next_cursor"
	]) || !Array.isArray(n.resources) || typeof n.has_more != "boolean" || !(n.next_cursor === null || typeof n.next_cursor == "string" && n.next_cursor.length > 0 && n.next_cursor.length <= 4096) || n.has_more !== (n.next_cursor !== null)) throw Error("invalid resource list response");
	let r = n.resources.map((e) => Gc(e, t));
	if (new Set(r.map((e) => e.id)).size !== r.length) throw Error("invalid resource list response");
	return {
		resources: r,
		has_more: n.has_more,
		next_cursor: n.next_cursor
	};
}
function Xc(e, t) {
	let n = Lc(e);
	if (!n || !Rc(n, ["folder"]) || t !== void 0 && !zc(t)) throw Error("invalid folder response");
	let r = Kc(n.folder);
	if (t !== void 0 && r.id !== t) throw Error("invalid folder response");
	return r;
}
function Zc(e) {
	let t = Xc(e);
	if (t.parent_id !== null || t.name !== null) throw Error("invalid folder response");
	return t;
}
function Qc(e, t) {
	let n = Lc(e);
	if (!zc(t) || !n || !Rc(n, ["folders"]) || !Array.isArray(n.folders)) throw Error("invalid folder list response");
	let r = n.folders.map(Kc);
	if (r.some((e, n) => e.parent_id !== t || e.name === null || n > 0 && Wc(r[n - 1].name, e.name) >= 0) || new Set(r.map((e) => e.id)).size !== r.length) throw Error("invalid folder list response");
	return r;
}
function $c(e, t) {
	let n = Lc(e);
	if (!n || !Rc(n, ["tag"]) || t !== void 0 && !zc(t)) throw Error("invalid tag response");
	let r = qc(n.tag);
	if (t !== void 0 && r.id !== t) throw Error("invalid tag response");
	return r;
}
function el(e) {
	let t = Lc(e);
	if (!t || !Rc(t, ["tags"]) || !Array.isArray(t.tags)) throw Error("invalid tag list response");
	let n = t.tags.map(qc);
	if (n.some((e, t) => t > 0 && Wc(n[t - 1].name, e.name) >= 0) || new Set(n.map((e) => e.id)).size !== n.length) throw Error("invalid tag list response");
	return n;
}
function tl(e, t) {
	let n = Lc(e);
	if (!zc(t) || !n || !Rc(n, ["deleted_tag_id"]) || n.deleted_tag_id !== t) throw Error("invalid tag deletion response");
	return t;
}
function nl(e = {}) {
	let t = new URLSearchParams({
		state: "active",
		limit: "20"
	});
	if (e.folderID !== void 0) {
		if (!zc(e.folderID)) throw Error("invalid resource query");
		t.set("folder_id", String(e.folderID));
	}
	if (e.query !== void 0) {
		if (!Uc(e.query, !0)) throw Error("invalid resource query");
		t.set("q", e.query);
	}
	if (e.tagID !== void 0) {
		if (!zc(e.tagID)) throw Error("invalid resource query");
		t.set("tag_id", String(e.tagID));
	}
	if (e.type !== void 0) {
		if (e.type !== "file" && e.type !== "text" && e.type !== "image") throw Error("invalid resource query");
		t.set("type", e.type);
	}
	for (let [n, r] of [["created_from", e.createdFrom], ["created_to", e.createdTo]]) {
		if (r === void 0) continue;
		let e = /^\d{4}-\d{2}-\d{2}$/.test(r) ? /* @__PURE__ */ new Date(`${r}T00:00:00Z`) : /* @__PURE__ */ new Date(NaN);
		if (Number.isNaN(e.getTime()) || e.toISOString().slice(0, 10) !== r || r < "1970-01-01" || r >= "9999-01-01") throw Error("invalid resource query");
		t.set(n, r);
	}
	if (e.createdFrom && e.createdTo && e.createdFrom > e.createdTo) throw Error("invalid resource query");
	if (e.publication !== void 0) {
		if (e.publication !== "public" && e.publication !== "private") throw Error("invalid resource query");
		t.set("publication", e.publication);
	}
	if (e.cursor !== void 0) {
		if (!e.cursor || e.cursor.length > 4096) throw Error("invalid resource query");
		t.set("cursor", e.cursor);
	}
	return t.toString().replaceAll("+", "%20");
}
// src/admin.ts
var rl = [
	"can_login",
	"can_upload_web",
	"can_upload_api",
	"can_publish_public",
	"can_create_private_share",
	"can_share_folder",
	"can_create_api_token"
], il = [
	"storage_quota_bytes",
	"max_file_size_bytes",
	"max_file_count",
	"monthly_egress_bytes",
	"download_bandwidth_bps",
	"max_share_lifetime_seconds",
	"max_share_downloads"
];
function al(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function ol(e, t) {
	let n = [...t].sort(), r = Object.keys(e).sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function sl(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function cl(e) {
	return Number.isSafeInteger(e) && Number(e) >= 0;
}
function ll(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function ul(e, t) {
	return typeof e == "string" && e.length > 0 && [...e].length <= t && e.trim() === e && !/\p{Cc}/u.test(e);
}
function dl(e, t) {
	let n = al(e);
	return !n || !ol(n, [...rl]) || !rl.every((e) => t && n[e] === null || typeof n[e] == "boolean") ? null : n;
}
function fl(e, t) {
	let n = al(e);
	return !n || !ol(n, [...il]) || !il.every((e) => t && n[e] === null || cl(n[e])) ? null : n;
}
function pl(e) {
	let t = al(e);
	return t && ol(t, [
		"id",
		"name",
		"system_key",
		"status",
		"policy_version"
	]) && sl(t.id) && ul(t.name, 255) && (t.system_key === null || t.system_key === "default_admin" || t.system_key === "default_user") && (t.status === "active" || t.status === "disabled") && sl(t.policy_version) ? t : null;
}
function ml(e) {
	let t = al(e), n = dl(t?.capabilities, !1), r = fl(t?.numeric_limits, !1);
	if (!t || !ol(t, [
		"id",
		"name",
		"system_key",
		"status",
		"policy_version",
		"capabilities",
		"numeric_limits",
		"created_at",
		"updated_at"
	]) || !sl(t.id) || !ul(t.name, 255) || t.system_key !== null && t.system_key !== "default_admin" && t.system_key !== "default_user" || t.status !== "active" && t.status !== "disabled" || !sl(t.policy_version) || !n || !r || !ll(t.created_at) || !ll(t.updated_at)) throw Error("invalid group response");
	return t;
}
function hl(e) {
	let t = al(e);
	if (!t || !ol(t, [
		"id",
		"username",
		"role",
		"status",
		"group",
		"created_at",
		"updated_at"
	]) || !sl(t.id) || !ul(t.username, 191) || t.role !== "admin" && t.role !== "user" || t.status !== "active" && t.status !== "disabled" || !pl(t.group) || !ll(t.created_at) || !ll(t.updated_at)) throw Error("invalid user response");
	return t;
}
function gl(e, t, n) {
	let r = al(e), i = al(r?.resource);
	if (!r || !ol(r, [
		"owner_user_id",
		"resource",
		"publication_state"
	]) || !sl(r.owner_user_id) || !sl(i?.id) || n !== void 0 && r.owner_user_id !== n) throw Error("invalid admin resource item");
	let a = Jc({ resource: r.resource }, t ?? i.id);
	return {
		owner_user_id: r.owner_user_id,
		resource: a,
		publication_state: zo(r.publication_state, a.id)
	};
}
function _l(e, t = null) {
	let n = al(e);
	if (!n || !ol(n, [
		"resources",
		"has_more",
		"next_before_id"
	]) || !Array.isArray(n.resources) || typeof n.has_more != "boolean" || !(n.next_before_id === null || sl(n.next_before_id)) || n.has_more !== (n.next_before_id !== null) || n.resources.length > 100) throw Error("invalid admin resource page response");
	let r = n.resources.map((e) => gl(e));
	if (t !== null && !sl(t) || r.some((e) => t !== null && e.resource.id >= t) || r.some((e, t) => t > 0 && e.resource.id >= r[t - 1].resource.id) || n.has_more && (r.length === 0 || n.next_before_id !== r.at(-1)?.resource.id)) throw Error("invalid admin resource cursor");
	return {
		resources: r,
		has_more: n.has_more,
		next_before_id: n.next_before_id
	};
}
function vl(e, t, n, r, i = "", a = t.publication) {
	let o = zo(e, t.resource_id), s = t.publication, c = o.publication, l = !1;
	if (n === "publish" || n === "clear-publish" ? l = !s && (n === "publish" ? !t.active_block : !!t.active_block) && !o.active_block && !(!c || c.state !== "active" || c.publisher !== r || a && (c.id === a.id || c.public_id === a.public_id)) : n === "clear" ? l = !s && !!t.active_block && !c && !o.active_block : n === "revoke" ? l = !!s && !c && o.active_block?.reason === i : s && c && !t.active_block && !o.active_block && (l = c.id === s.id && c.publisher === s.publisher && c.published_at === s.published_at && (n === "rotate" ? s.state !== "hidden" && c.state === s.state && c.public_id !== s.public_id : c.public_id === s.public_id && (n === "hide" ? s.state === "active" && c.state === "hidden" : s.state === "hidden" && c.state === "active"))), !l) throw Error("publication outcome cannot be verified");
	return o;
}
function yl(e, t, n) {
	let r = al(e);
	if (!r || !ol(r, [
		t,
		"has_more",
		"next_before_id"
	]) || !Array.isArray(r[t]) || typeof r.has_more != "boolean" || !(r.next_before_id === null || sl(r.next_before_id)) || r.has_more !== (r.next_before_id !== null)) throw Error("invalid admin page response");
	let i = t === "groups" ? r[t].map(ml) : r[t].map(hl);
	if (n !== null && !sl(n) || i.some((e) => n !== null && e.id >= n) || i.some((e, t) => t > 0 && e.id >= i[t - 1].id) || r.has_more && (i.length === 0 || r.next_before_id !== i.at(-1)?.id)) throw Error("invalid admin page response");
	return {
		[t]: i,
		has_more: r.has_more,
		next_before_id: r.next_before_id
	};
}
function bl(e, t = null) {
	return yl(e, "groups", t);
}
function xl(e, t = null) {
	return yl(e, "users", t);
}
function Sl(e, t) {
	let n = al(t), r = al(e);
	return n ? !!r && Object.entries(n).every(([e, t]) => Sl(r?.[e], t)) : e === t;
}
function Cl(e, t = {}) {
	let n = al(e);
	if (!n || !ol(n, ["group"])) throw Error("invalid group response");
	let r = ml(n.group);
	if (!Sl(r, t)) throw Error("invalid group target response");
	return r;
}
function wl(e, t = {}) {
	let n = al(e);
	if (!n || !ol(n, ["user"])) throw Error("invalid user response");
	let r = hl(n.user);
	if (!Sl(r, t)) throw Error("invalid user target response");
	return r;
}
function Tl(e, t = {}) {
	let n = al(e), r = al(n?.policy_override), i = dl(r?.capabilities, !0), a = fl(r?.numeric_limits, !0);
	if (!n || !ol(n, ["policy_override"]) || !r || !ol(r, [
		"user_id",
		"policy_version",
		"capabilities",
		"numeric_limits",
		"created_at",
		"updated_at"
	]) || !sl(r.user_id) || !sl(r.policy_version) || !i || !a || !ll(r.created_at) || !ll(r.updated_at)) throw Error("invalid policy override response");
	if (!Sl(r, t)) throw Error("invalid policy override target response");
	return r;
}
function El(e, t) {
	let n = al(e);
	if (!sl(t) || !n || !ol(n, ["deleted_group_id"]) || n.deleted_group_id !== t) throw Error("invalid group deletion response");
	return t;
}
// src/UsageCards.vue?vue&type=script&setup=true&lang.ts
var Dl = { class: "usage-grid" }, Ol = { key: 0 }, kl = {
	key: 0,
	class: "usage-meter"
}, Al = ["aria-label", "value"], jl = { class: "usage-notes" }, Ml = { key: 0 }, Nl = /* @__PURE__ */ Kn({
	__name: "UsageCards",
	props: {
		stats: {},
		locale: {}
	},
	setup(e) {
		let t = e, n = $(() => t.locale === "en"), r = (e) => Yo(e, t.locale), i = (e) => e.toLocaleString(t.locale), a = $(() => {
			let { storage: e, monthly_egress: a } = t.stats, o = "effective_download_bandwidth_bps" in t.stats ? t.stats : null;
			return [
				{
					name: n.value ? "Storage" : "存储空间",
					used: e.committed_bytes,
					reserved: e.reserved_bytes,
					limit: o?.storage.limit_bytes,
					format: r
				},
				{
					name: n.value ? "Files" : "文件数量",
					used: e.committed_count,
					reserved: e.reserved_count,
					limit: o?.storage.limit_count,
					format: i
				},
				{
					name: n.value ? "Monthly transfer" : "本月流量",
					used: a.committed_bytes,
					reserved: a.reserved_bytes,
					limit: o?.monthly_egress.limit_bytes,
					format: r
				}
			].map((e) => ({
				...e,
				percent: Jo(e.used, e.reserved, e.limit ?? 0)
			}));
		});
		return (t, i) => (Y(), X(J, null, [Z("div", Dl, [(Y(!0), X(J, null, q(a.value, (e) => (Y(), X("article", {
			key: e.name,
			class: "usage-card"
		}, [
			Z("h3", null, z(e.name), 1),
			Z("p", null, [
				Z("strong", null, z(e.format(e.used)), 1),
				i[0] ||= Si(),
				e.limit === void 0 ? Q("", !0) : (Y(), X("span", Ol, "/ " + z(e.limit ? e.format(e.limit) : n.value ? "Unlimited" : "不限"), 1))
			]),
			e.percent === null ? Q("", !0) : (Y(), X("div", kl, [Z("progress", {
				"aria-label": e.name,
				value: e.percent,
				max: "100"
			}, null, 8, Al), Z("span", null, z(e.reserved ? n.value ? "Incl. reserved" : "含预留" : "") + " " + z(e.percent) + "%", 1)])),
			Z("small", null, [Si(z(n.value ? "Reserved" : "预留") + " " + z(e.format(e.reserved)), 1), e.limit ? (Y(), X(J, { key: 0 }, [Si(" · " + z(n.value ? "Available" : "可用") + " " + z(e.format(Math.max(0, e.limit - e.used - e.reserved))), 1)], 64)) : Q("", !0)])
		]))), 128))]), Z("div", jl, [Z("span", null, z(n.value ? "Transfer period (UTC)" : "流量周期（UTC）") + " " + z(e.stats.monthly_egress.period_start_utc.slice(0, 10)) + " → " + z(e.stats.monthly_egress.period_end_utc.slice(0, 10)) + " " + z(n.value ? "(exclusive)" : "（不含）"), 1), "effective_download_bandwidth_bps" in e.stats ? (Y(), X("span", Ml, z(n.value ? "Download limit" : "下载限速") + " · " + z(e.stats.effective_download_bandwidth_bps ? r(e.stats.effective_download_bandwidth_bps) + "/s" : n.value ? "No limit" : "不限速"), 1)) : Q("", !0)])], 64));
	}
}), Pl = {
	class: "admin-card publication-stats",
	"aria-labelledby": "publication-stats-title"
}, Fl = { id: "publication-stats-title" }, Il = ["aria-pressed", "onClick"], Ll = {
	key: 0,
	role: "alert"
}, Rl = {
	key: 1,
	role: "status"
}, zl = {
	key: 0,
	role: "status"
}, Bl = {
	key: 1,
	role: "status"
}, Vl = { class: "trend-totals" }, Hl = { class: "access-plot" }, Ul = { class: "axis-y" }, Wl = ["points"], Gl = ["points"], Kl = ["d"], ql = { class: "axis-x" }, Jl = [
	"max",
	"aria-label",
	"aria-valuetext"
], Yl = ["aria-label"], Xl = { value: "views" }, Zl = { value: "downloads" }, Ql = { key: 0 }, $l = { key: 1 }, eu = /*#__PURE__*/ ((e, t) => {
	let n = e.__vccOpts || e;
	for (let [e, r] of t) n[e] = r;
	return n;
})(/* @__PURE__ */ Kn({
	__name: "PublicationStats",
	props: {
		locale: {},
		revision: {}
	},
	setup(e) {
		let t = e, n = $(() => t.locale === "en"), r = /* @__PURE__ */ G(7), i = /* @__PURE__ */ G("views"), a = /* @__PURE__ */ G(6), o = /* @__PURE__ */ G(0), s = /* @__PURE__ */ G(), c = /* @__PURE__ */ G(!1);
		En([
			r,
			o,
			() => t.revision
		], async ([e], t, n) => {
			let r = !0;
			n(() => {
				r = !1;
			}), s.value = void 0, c.value = !1, a.value = e - 1;
			try {
				let t = await window.gfsAdminAPI.publicationStats(e);
				r && (s.value = qo(t, e), !d.value.length && s.value.top.length && (i.value = i.value === "views" ? "downloads" : "views"));
			} catch {
				r && (c.value = !0);
			}
		}, { immediate: !0 });
		let l = $(() => s.value?.daily ?? []), u = $(() => l.value[a.value]), d = $(() => {
			let e = i.value;
			return (s.value?.top ?? []).filter((t) => t[e] > 0).sort((t, n) => n[e] - t[e] || t.publication_id - n.publication_id).slice(0, 10);
		}), f = $(() => l.value.reduce((e, t) => e + t.views, 0)), p = $(() => l.value.reduce((e, t) => e + t.downloads, 0)), m = $(() => Math.max(2, Math.ceil(Math.max(...l.value.map((e) => Math.max(e.views, e.downloads))) / 2) * 2)), h = (e) => e * 1e3 / (r.value - 1);
		function g(e) {
			return l.value.map((t, n) => `${h(n)},${150 * (1 - t[e] / m.value)}`).join(" ");
		}
		function _(e) {
			if (e.pointerType !== "mouse") return;
			let t = e.currentTarget.getBoundingClientRect();
			a.value = Math.max(0, Math.min(r.value - 1, Math.round((e.clientX - t.left) / t.width * (r.value - 1))));
		}
		return (t, v) => (Y(), X("section", Pl, [Z("header", null, [Z("h3", Fl, z(n.value ? "Public access" : "公开访问分析"), 1), (Y(), X(J, null, q([7, 30], (e) => Z("button", {
			key: e,
			type: "button",
			class: "button button-quiet",
			"aria-pressed": r.value === e,
			onClick: (t) => r.value = e
		}, z(n.value ? `${e} days` : `近 ${e} 天`), 9, Il)), 64))]), c.value ? (Y(), X("p", Ll, [Si(z(n.value ? "Could not load access data." : "访问数据加载失败。") + " ", 1), Z("button", {
			class: "button button-secondary",
			onClick: v[0] ||= (e) => o.value++
		}, z(n.value ? "Retry" : "重试"), 1)])) : s.value ? (Y(), X(J, { key: 2 }, [Z("small", null, z(l.value[0].date) + " → " + z(s.value.as_of_utc.slice(0, 16).replace("T", " ")) + " UTC · " + z(n.value ? "Partial last day" : "末日未结束"), 1), s.value.has_history ? !f.value && !p.value ? (Y(), X("p", Bl, z(n.value ? "No public access in this period." : "此期间无公开访问。"), 1)) : (Y(), X(J, { key: 2 }, [
			Z("p", Vl, [Z("b", null, "━ " + z(n.value ? "Views" : "浏览") + " " + z(f.value.toLocaleString(e.locale)), 1), Z("b", null, "┅ " + z(n.value ? "Downloads" : "下载") + " " + z(p.value.toLocaleString(e.locale)), 1)]),
			Z("div", Hl, [
				Z("div", Ul, [
					Z("span", null, z(m.value), 1),
					Z("span", null, z(m.value / 2), 1),
					v[3] ||= Z("span", null, "0", -1)
				]),
				(Y(), X("svg", {
					viewBox: "0 0 1000 150",
					preserveAspectRatio: "none",
					"aria-hidden": "true",
					onPointermove: _
				}, [
					v[4] ||= Z("path", {
						d: "M0 0H1000 M0 75H1000 M0 150H1000",
						stroke: "#c5d5e8"
					}, null, -1),
					Z("polyline", {
						points: g("views"),
						stroke: "#0067bf"
					}, null, 8, Wl),
					Z("polyline", {
						points: g("downloads"),
						stroke: "#007665",
						"stroke-dasharray": "6 4"
					}, null, 8, Gl),
					Z("path", {
						d: `M${h(a.value)} 0v150`,
						stroke: "#617995",
						"stroke-dasharray": "3 3",
						"vector-effect": "non-scaling-stroke"
					}, null, 8, Kl)
				], 32)),
				Z("div", ql, [(Y(!0), X(J, null, q(r.value === 7 ? [
					0,
					2,
					4,
					6
				] : [
					0,
					7,
					14,
					21,
					29
				], (e) => (Y(), X("span", {
					key: e,
					style: ae({ left: `${h(e) / 10}%` })
				}, z(l.value[e].date.slice(5)), 5))), 128))]),
				K(Z("input", {
					type: "range",
					min: "0",
					max: r.value - 1,
					"onUpdate:modelValue": v[1] ||= (e) => a.value = e,
					"aria-label": n.value ? "Inspect date" : "查看日期",
					"aria-valuetext": u.value.date
				}, null, 8, Jl), [[
					Va,
					a.value,
					void 0,
					{ number: !0 }
				]])
			]),
			Z("output", null, z(u.value.date) + " · " + z(n.value ? "Views" : "浏览") + " " + z(u.value.views) + " · " + z(n.value ? "Downloads" : "下载") + " " + z(u.value.downloads), 1),
			Z("header", null, [Z("h4", null, z(n.value ? "Top active publications" : "热门公开资源"), 1), K(Z("select", {
				"onUpdate:modelValue": v[2] ||= (e) => i.value = e,
				"aria-label": n.value ? "Rank by" : "排行依据"
			}, [Z("option", Xl, z(n.value ? "By views" : "按浏览量"), 1), Z("option", Zl, z(n.value ? "By downloads" : "按下载量"), 1)], 8, Yl), [[Wa, i.value]])]),
			d.value.length ? (Y(), X("table", Ql, [Z("thead", null, [Z("tr", null, [
				Z("th", null, z(n.value ? "Name" : "名称"), 1),
				Z("th", null, z(n.value ? "Views" : "浏览"), 1),
				Z("th", null, z(n.value ? "Downloads" : "下载"), 1)
			])]), Z("tbody", null, [(Y(!0), X(J, null, q(d.value, (e) => (Y(), X("tr", { key: e.publication_id }, [
				Z("td", null, [Si(z(e.name) + " ", 1), Z("small", null, "#" + z(e.publication_id), 1)]),
				Z("td", null, z(e.views), 1),
				Z("td", null, z(e.downloads), 1)
			]))), 128))])])) : (Y(), X("p", $l, z(n.value ? "No active publications for this ranking." : "暂无符合条件的公开资源。"), 1)),
			Z("small", null, z(n.value ? "Totals retain past events. Rankings show up to 10 active publications. Downloads count starts, not completed transfers." : "合计保留历史事件，排行仅列当前有效发布的前 10 项。下载按开始次数统计，不代表传输完成。"), 1)
		], 64)) : (Y(), X("p", zl, z(n.value ? "No recorded public access yet." : "尚无公开访问记录。"), 1))], 64)) : (Y(), X("p", Rl, z(n.value ? "Loading…" : "加载中…"), 1))]));
	}
}), [["__scopeId", "data-v-e4bffa9d"]]), tu = {
	key: 0,
	class: "admin-panel",
	"aria-labelledby": "admin-title"
}, nu = { class: "admin-heading" }, ru = { id: "admin-title" }, iu = ["disabled"], au = {
	key: 1,
	class: "status-line error",
	role: "alert"
}, ou = {
	key: 2,
	class: "status-line error",
	role: "alert"
}, su = {
	key: 3,
	class: "status-line error",
	role: "alert"
}, cu = {
	key: 4,
	class: "status-line error",
	role: "alert"
}, lu = {
	key: 5,
	class: "status-line",
	role: "status"
}, uu = ["aria-label"], du = [
	"data-tab",
	"aria-pressed",
	"onClick"
], fu = ["hidden", "aria-label"], pu = ["disabled"], mu = { class: "sr-only" }, hu = ["hidden"], gu = { class: "admin-note" }, _u = { class: "admin-actions" }, vu = ["disabled"], yu = ["hidden"], bu = ["hidden"], xu = {
	value: "",
	disabled: ""
}, Su = ["value"], Cu = ["disabled"], wu = ["hidden"], Tu = { value: "active" }, Eu = { value: "disabled" }, Du = { class: "admin-policy" }, Ou = ["onUpdate:modelValue"], ku = { class: "admin-limits" }, Au = ["onUpdate:modelValue"], ju = ["disabled"], Mu = ["hidden"], Nu = { class: "admin-section-heading" }, Pu = {
	key: 0,
	class: "admin-empty"
}, Fu = { class: "admin-list" }, Iu = ["onSubmit"], Lu = { class: "admin-identity" }, Ru = { class: "admin-inline" }, zu = ["onUpdate:modelValue"], Bu = ["onUpdate:modelValue"], Vu = { value: "active" }, Hu = { value: "disabled" }, Uu = { class: "admin-policy" }, Wu = ["onUpdate:modelValue"], Gu = { class: "admin-limits" }, Ku = ["onUpdate:modelValue"], qu = { class: "admin-actions" }, Ju = ["disabled"], Yu = ["disabled", "onClick"], Xu = {
	key: 1,
	class: "admin-note"
}, Zu = ["disabled"], Qu = ["hidden"], $u = { class: "admin-section-heading" }, ed = {
	key: 0,
	class: "admin-empty"
}, td = { class: "admin-list" }, nd = ["data-resource-id"], rd = { class: "admin-identity" }, id = { class: "admin-resource-facts" }, ad = {
	key: 0,
	class: "admin-note"
}, od = { key: 1 }, sd = { key: 2 }, cd = {
	key: 0,
	class: "admin-publication-id"
}, ld = { class: "admin-actions" }, ud = ["onClick"], dd = ["onClick"], fd = ["onClick"], pd = ["onClick"], md = ["onClick"], hd = ["onClick"], gd = ["onClick"], _d = ["onSubmit"], vd = ["onUpdate:modelValue"], yd = {
	class: "button button-danger",
	type: "submit",
	"data-govern": "revoke"
}, bd = ["disabled"], xd = ["hidden"], Sd = { class: "admin-section-heading" }, Cd = {
	key: 0,
	class: "admin-empty"
}, wd = { class: "admin-list" }, Td = { class: "admin-identity" }, Ed = { class: "admin-inline" }, Dd = [
	"value",
	"disabled",
	"onChange"
], Od = ["value"], kd = ["disabled", "onClick"], Ad = ["disabled", "onClick"], jd = ["disabled"], Md = ["hidden"], Nd = { class: "admin-section-heading" }, Pd = { class: "admin-note" }, Fd = { class: "admin-policy admin-override" }, Id = ["onUpdate:modelValue"], Ld = { value: "" }, Rd = { value: "true" }, zd = { value: "false" }, Bd = { class: "admin-limits admin-override" }, Vd = ["onUpdate:modelValue", "placeholder"], Hd = { class: "admin-actions" }, Ud = ["disabled"], Wd = ["disabled"], Gd = /* @__PURE__ */ Kn({
	__name: "AdminPanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G("siteStats"), r = [
			"siteStats",
			"users",
			"groups",
			"resources",
			"indexing"
		];
		Tn(() => {
			let e = go.value === "admin" && n.value === "indexing";
			document.getElementById("listener-slot").hidden = !e, e || window.dispatchEvent(new Event("gfs:leave-settings"));
		});
		let i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G(!1), o = /* @__PURE__ */ G(!1), s = /* @__PURE__ */ G(!1), c = /* @__PURE__ */ G(!1), l = /* @__PURE__ */ G(!1), u = /* @__PURE__ */ G(!1), d = /* @__PURE__ */ G(!1), f = null, p = /* @__PURE__ */ G(null), m = /* @__PURE__ */ G(null), h = /* @__PURE__ */ G(!1), g = /* @__PURE__ */ G([]), _ = /* @__PURE__ */ G([]), v = /* @__PURE__ */ G(null), y = /* @__PURE__ */ G(null), b = /* @__PURE__ */ G([]), x = /* @__PURE__ */ G(!1), S = /* @__PURE__ */ G(null), C = /* @__PURE__ */ G({}), w = /* @__PURE__ */ new Map(), T = /* @__PURE__ */ G(!1), E = /* @__PURE__ */ G(!1), ee = /* @__PURE__ */ G(null), D = /* @__PURE__ */ G(null), O = /* @__PURE__ */ G(""), k = /* @__PURE__ */ G(""), te = /* @__PURE__ */ G({}), A = /* @__PURE__ */ G(oe()), j = /* @__PURE__ */ G({
			username: "",
			password: "",
			group_id: ""
		}), ne = /* @__PURE__ */ G(se()), M = 0, re = 0, N = $(() => t.value === "en" ? {
			recycled: "Recycled",
			publish: "Publish for owner",
			hide: "Hide",
			unhide: "Unhide",
			rotate: "Rotate public ID",
			revoke: "Permanently revoke",
			reason: "Revocation reason",
			clearBlock: "Clear block only",
			clearPublish: "Clear block and publish a new generation",
			recheck: "Read current state",
			createUser: "New user",
			sequence: "05 / ADMINISTRATION",
			title: "People and policy",
			description: "Manage accounts, groups, and the policy overrides that shape their access.",
			refresh: "Refresh",
			loading: "Loading administration...",
			users: "Users",
			groups: "Groups",
			resources: "All resources",
			username: "Username",
			password: "Temporary password",
			group: "Group",
			create: "Create",
			active: "Active",
			disabled: "Disabled",
			enable: "Enable",
			disable: "Disable",
			move: "Move",
			save: "Save group",
			newGroup: "New group",
			name: "Name",
			status: "Status",
			delete: "Delete",
			system: "System group",
			policy: "Policy",
			override: "User override",
			chooseUser: "Choose a user to edit policy override.",
			saveOverride: "Save override",
			clearOverride: "Clear override",
			inherit: "Inherit",
			saved: "Saved.",
			empty: "Nothing here yet.",
			more: "Load older",
			error: "Administration data is unavailable.",
			conflict: "The data changed. Refresh and try again.",
			forbidden: "Administrator access is required.",
			siteStats: "Site totals",
			stored: "Stored",
			pending: "reserved",
			files: "files",
			transfer: "Monthly transfer",
			noPublication: "Not published",
			publication: "Published",
			unpublished: "Unpublished",
			hidden: "Hidden",
			blocked: "Blocked",
			indexing: "Search indexing",
			indexingHint: "Disabled by default. When enabled, the public catalog and current publications enter the sitemap; private Shares remain excluded.",
			indexingEnable: "Enable indexing",
			indexingDisable: "Disable indexing",
			indexingConfirm: "Allow search engines to index the public catalog?"
		} : {
			recycled: "已回收",
			publish: "代所有者发布",
			hide: "隐藏",
			unhide: "解除隐藏",
			rotate: "轮换公开 ID",
			revoke: "永久撤销",
			reason: "撤销原因",
			clearBlock: "仅清除阻断",
			clearPublish: "清除阻断并发布新代次",
			recheck: "读取当前状态",
			sequence: "05 / 管理后台",
			title: "用户与策略",
			description: "管理账号、用户组，以及影响账号权限的单用户覆盖策略。",
			refresh: "刷新",
			loading: "正在读取管理数据...",
			users: "用户",
			groups: "用户组",
			resources: "全站资源",
			createUser: "创建用户",
			username: "用户名",
			password: "初始密码",
			group: "用户组",
			create: "创建",
			active: "有效",
			disabled: "已禁用",
			enable: "启用",
			disable: "禁用",
			move: "转移",
			save: "保存用户组",
			newGroup: "新建用户组",
			name: "名称",
			status: "状态",
			delete: "删除",
			system: "系统用户组",
			policy: "策略",
			override: "单用户覆盖",
			chooseUser: "选择一个用户编辑覆盖策略。",
			saveOverride: "保存覆盖策略",
			clearOverride: "清除覆盖",
			inherit: "继承",
			saved: "已保存。",
			empty: "暂无数据。",
			more: "加载更早内容",
			error: "暂时无法读取管理数据。",
			conflict: "数据已变化，请刷新后重试。",
			forbidden: "需要管理员权限。",
			siteStats: "全站统计",
			stored: "已存储",
			pending: "预留",
			files: "个文件",
			transfer: "本月流量",
			noPublication: "未发布",
			publication: "已发布",
			unpublished: "已取消公开",
			hidden: "已隐藏",
			blocked: "已阻断",
			indexing: "搜索引擎索引",
			indexingHint: "默认关闭。开启后公开目录及当前公开资源进入 sitemap；私密分享始终排除。",
			indexingEnable: "开启索引",
			indexingDisable: "关闭索引",
			indexingConfirm: "允许搜索引擎索引公开目录？"
		}), ie = $(() => t.value === "en" ? {
			can_login: "Sign in",
			can_upload_web: "Web upload",
			can_upload_api: "API upload",
			can_publish_public: "Public publishing",
			can_create_private_share: "Create Shares",
			can_share_folder: "Share folders",
			can_create_api_token: "API tokens"
		} : {
			can_login: "登录",
			can_upload_web: "网页上传",
			can_upload_api: "API 上传",
			can_publish_public: "公开发布",
			can_create_private_share: "创建分享",
			can_share_folder: "分享文件夹",
			can_create_api_token: "API Token"
		}), ae = $(() => t.value === "en" ? {
			storage_quota_bytes: "Storage quota",
			max_file_size_bytes: "File size limit",
			max_file_count: "File count limit",
			monthly_egress_bytes: "Monthly transfer limit",
			download_bandwidth_bps: "Download bandwidth",
			max_share_lifetime_seconds: "Share lifetime",
			max_share_downloads: "Share downloads"
		} : {
			storage_quota_bytes: "存储配额",
			max_file_size_bytes: "单文件上限",
			max_file_count: "文件数上限",
			monthly_egress_bytes: "月流量上限",
			download_bandwidth_bps: "下载带宽",
			max_share_lifetime_seconds: "分享期限",
			max_share_downloads: "分享次数"
		});
		function oe() {
			return {
				name: "",
				status: "active",
				capabilities: Object.fromEntries(rl.map((e) => [e, !0])),
				numeric_limits: Object.fromEntries(il.map((e) => [e, 0]))
			};
		}
		function se() {
			return {
				capabilities: Object.fromEntries(rl.map((e) => [e, ""])),
				numeric_limits: Object.fromEntries(il.map((e) => [e, ""]))
			};
		}
		function ce(e) {
			return {
				name: e.name,
				status: e.status,
				capabilities: { ...e.capabilities },
				numeric_limits: { ...e.numeric_limits }
			};
		}
		function P(e, t) {
			k.value = e, O.value = t;
		}
		function ue(e) {
			return typeof e == "object" && e && "code" in e && typeof e.code == "string" ? e.code : "";
		}
		function de(e) {
			s.value = e, window.dispatchEvent(new CustomEvent("gfs:admin-busy", { detail: { busy: e } }));
		}
		function F() {
			n.value = "siteStats", M++, o.value = !1, de(!1), d.value = !1, f = null, l.value = !1, u.value = !1, h.value = !1, m.value = null, c.value = !1, p.value = null, g.value = [], _.value = [], b.value = [], C.value = {}, w.clear(), v.value = null, y.value = null, T.value = !1, E.value = !1, x.value = !1, ee.value = null, D.value = null, S.value = null, te.value = {}, A.value = oe(), j.value = {
				username: "",
				password: "",
				group_id: ""
			}, ne.value = se(), P("", "");
		}
		function I(e) {
			if (!e || typeof e != "object" || Array.isArray(e)) throw Error("invalid indexing setting");
			let t = e;
			if (Object.keys(t).sort().join() !== "enabled,version" || typeof t.enabled != "boolean" || !Number.isSafeInteger(t.version) || Number(t.version) <= 0) throw Error("invalid indexing setting");
			return {
				enabled: t.enabled,
				version: Number(t.version)
			};
		}
		async function fe() {
			let e = I(await Se(window.gfsAdminAPI.getIndexing()));
			return m.value = e, h.value = !1, e;
		}
		async function pe() {
			try {
				await fe();
			} catch {
				m.value = null, h.value = !0;
			}
		}
		async function L() {
			let e = m.value;
			!e || s.value || d.value || !e.enabled && !window.confirm(N.value.indexingConfirm) || await Ce(async () => {
				let t = I(await Se(window.gfsAdminAPI.setIndexing(!e.enabled, e.version)));
				if (t.enabled === e.enabled || t.version !== e.version + 1) throw Error("invalid indexing response");
				m.value = t;
			}, async () => {
				let t = await fe();
				if (t.enabled !== !e.enabled || t.version !== e.version + 1) throw Error("indexing result uncertain");
			});
		}
		function R(e) {
			return te.value[e.id] ?? (te.value[e.id] = ce(e));
		}
		async function me() {
			if (!i.value || !a.value || o.value || s.value) return;
			let e = M;
			o.value = !0, c.value = !1, u.value = !1;
			try {
				let [t, n, r] = await Promise.all([
					window.gfsAdminAPI.listGroups(null),
					window.gfsAdminAPI.listUsers(null),
					window.gfsAdminAPI.listAdminResources(null).then((e) => _l(e)).catch(() => null)
				]), a = bl(t), o = xl(n), s = r;
				if (!i.value || e !== M) return;
				g.value = a.groups, _.value = o.users, u.value = !s, s && (b.value = s.resources, Ee(), x.value = s.has_more, S.value = s.next_before_id), T.value = a.has_more, ee.value = a.next_before_id, E.value = o.has_more, D.value = o.next_before_id, te.value = Object.fromEntries(g.value.map((e) => [e.id, ce(e)])), v.value && await Fe(v.value), d.value && f && (await f(), e === M && (d.value = !1, f = null, P("success", N.value.saved)));
			} catch {
				i.value && e === M && (c.value = !0);
			} finally {
				e === M && (o.value = !1);
			}
		}
		async function he() {
			if (!x.value || o.value || s.value) return;
			let e = M, t = S.value;
			o.value = !0, c.value = !1;
			try {
				let n = _l(await window.gfsAdminAPI.listAdminResources(t), t);
				if (e !== M) return;
				b.value = [...b.value, ...n.resources], Ee(), x.value = n.has_more, S.value = n.next_before_id, u.value = !1;
			} catch {
				e === M && (u.value = !0);
			} finally {
				e === M && (o.value = !1);
			}
		}
		async function ge() {
			let e = M, t = ++re;
			l.value = !1;
			try {
				let n = Ko(await window.gfsAdminAPI.stats());
				t === re && e === M && a.value && (p.value = n);
			} catch {
				t === re && e === M && (p.value = null, l.value = !0);
			}
		}
		let B = /* @__PURE__ */ G(0);
		function _e() {
			B.value++, me(), ge(), pe();
		}
		async function ve() {
			if (!T.value || o.value || s.value) return;
			let e = M, t = ee.value;
			o.value = !0, c.value = !1;
			try {
				let n = bl(await window.gfsAdminAPI.listGroups(t), t);
				if (e !== M) return;
				g.value = [...g.value, ...n.groups], T.value = n.has_more, ee.value = n.next_before_id, n.groups.forEach((e) => R(e));
			} catch {
				e === M && (c.value = !0);
			} finally {
				e === M && (o.value = !1);
			}
		}
		async function V() {
			if (!E.value || o.value || s.value) return;
			let e = M, t = D.value;
			o.value = !0, c.value = !1;
			try {
				let n = xl(await window.gfsAdminAPI.listUsers(t), t);
				if (e !== M) return;
				_.value = [..._.value, ...n.users], E.value = n.has_more, D.value = n.next_before_id;
			} catch {
				e === M && (c.value = !0);
			} finally {
				e === M && (o.value = !1);
			}
		}
		let ye = (e) => Yo(e, t.value);
		function be(e) {
			let t = typeof e == "object" && e && "status" in e ? Number(e.status) : 0;
			return ![
				400,
				401,
				403,
				404,
				409,
				429
			].includes(t) || ue(e) === "response_contract_mismatch";
		}
		function xe() {
			return t.value === "en" ? "Outcome uncertain. Do not repeat the operation. Refresh to verify; creation needs manual reconciliation before starting a new session." : "操作结果不确定，请勿重复提交。刷新复查；创建操作需人工核对后再开始新会话。";
		}
		async function Se(e) {
			let t = M, n = await e;
			if (t !== M || !a.value) throw Error("stale administrator session");
			return n;
		}
		async function Ce(e, t = null) {
			if (!a.value || s.value || o.value || d.value) return;
			let n = M;
			de(!0), c.value = !1, P("", "");
			try {
				await e(), n === M && P("success", N.value.saved);
			} catch (e) {
				if (n !== M || !a.value) return;
				if (be(e)) {
					if (d.value = !0, f = t, P("error", xe()), t) try {
						await t(), n === M && (d.value = !1, f = null, P("success", N.value.saved));
					} catch {}
				} else P("error", ue(e) === "conflict" ? N.value.conflict : N.value.error);
			} finally {
				n === M && de(!1);
			}
		}
		function we(e) {
			g.value = g.value.map((t) => t.id === e.id ? e : t), te.value[e.id] = ce(e);
		}
		function Te(e) {
			_.value = _.value.map((t) => t.id === e.id ? e : t), v.value?.id === e.id && (v.value = e);
		}
		function Ee() {
			for (let e of b.value) e.publication_state.publication && w.set(e.resource.id, { ...e.publication_state.publication });
		}
		function De(e) {
			b.value = b.value.map((t) => t.resource.id === e.resource.id ? e : t), Ee();
		}
		async function H(e) {
			return gl(await Se(window.gfsAdminAPI.getAdminResource(e.resource.id)), e.resource.id, e.owner_user_id);
		}
		async function Oe(e) {
			if (s.value || o.value || d.value) return;
			let t = M;
			o.value = !0;
			try {
				De(await H(e)), u.value = !1;
			} catch {
				t === M && (u.value = !0);
			} finally {
				t === M && (o.value = !1);
			}
		}
		async function ke(e, n) {
			if (s.value || o.value || d.value) return;
			let r = M, i = {
				...e.publication_state,
				publication: e.publication_state.publication ? { ...e.publication_state.publication } : null,
				active_block: e.publication_state.active_block ? { ...e.publication_state.active_block } : null
			}, a = w.get(e.resource.id) ?? null, c = document.getElementById("account-name")?.textContent ?? "", l = C.value[e.resource.id] ?? "";
			if (n === "revoke" && (!l || [...l].length > 1024 || l.trim() !== l || /\p{Cc}/u.test(l))) {
				P("error", N.value.reason);
				return;
			}
			let f = {
				publish: N.value.publish,
				rotate: N.value.rotate,
				revoke: N.value.revoke,
				"clear-publish": N.value.clearPublish
			};
			if (n in f) {
				let r = t.value === "en" ? n === "revoke" ? "The old URLs can never be restored." : n === "rotate" ? "Old URLs will stop working." : "This makes the resource publicly accessible." : n === "revoke" ? "旧链接将永久失效，不能恢复。" : n === "rotate" ? "旧链接将立即失效。" : "资源将可被匿名访问。";
				if (!window.confirm(`${f[n]}: ${e.resource.name}? ${r}`)) return;
			}
			let p = (e) => vl(e, i, n, c, l, a);
			await Ce(async () => {
				try {
					let t = n === "publish" ? window.gfsAdminAPI.publishResource(e.resource.id) : n === "clear" || n === "clear-publish" ? window.gfsAdminAPI.clearPublicationBlock(e.resource.id, n === "clear-publish") : window.gfsAdminAPI.mutatePublication(i.publication.id, n, l), r = p(await Se(t));
					De({
						...e,
						publication_state: r
					}), delete C.value[e.resource.id];
				} catch (t) {
					if (r === M && ue(t) === "conflict") try {
						De(await H(e));
					} catch {
						r === M && (u.value = !0);
					}
					throw t;
				}
			}, async () => {
				let t = await H(e);
				if (n === "publish" || n === "clear-publish") throw De(t), Error("new generation identity was not received; manual reconciliation required");
				p(t.publication_state), De(t), delete C.value[e.resource.id];
			});
		}
		async function U(e) {
			let t = null;
			for (; a.value;) {
				let n = xl(await Se(window.gfsAdminAPI.listUsers(t)), t), r = n.users.find((t) => t.id === e);
				if (r) return r;
				if (!n.has_more || n.users.at(-1).id < e) break;
				t = n.next_before_id;
			}
			throw Error("user cannot be reconciled");
		}
		async function Ae() {
			let e = {
				...A.value,
				capabilities: { ...A.value.capabilities },
				numeric_limits: { ...A.value.numeric_limits }
			};
			await Ce(async () => {
				let t = Cl(await Se(window.gfsAdminAPI.createGroup(e)), {
					...e,
					status: e.status,
					system_key: null,
					policy_version: 1
				});
				g.value = [t, ...g.value.filter((e) => e.id !== t.id)], te.value[t.id] = ce(t), A.value = oe();
			});
		}
		async function je(e) {
			let t = ce({
				...e,
				...R(e),
				status: R(e).status
			}), n = {
				...t,
				status: t.status,
				id: e.id,
				system_key: e.system_key,
				policy_version: e.policy_version + 1
			};
			await Ce(async () => we(Cl(await Se(window.gfsAdminAPI.replaceGroup(e.id, {
				expected_policy_version: e.policy_version,
				...t
			})), n)), async () => we(Cl(await Se(window.gfsAdminAPI.getGroup(e.id)), n)));
		}
		async function Me(e) {
			if (e.system_key || d.value || !window.confirm(t.value === "en" ? `Delete ${e.name}?` : `确定删除 ${e.name}？`)) return;
			let n = () => {
				g.value = g.value.filter((t) => t.id !== e.id);
			}, r = M;
			await Ce(async () => {
				El(await Se(window.gfsAdminAPI.deleteGroup(e.id)), e.id), n();
			}, async () => {
				try {
					await Se(window.gfsAdminAPI.getGroup(e.id));
				} catch (e) {
					if (r === M && ue(e) === "not_found") {
						n();
						return;
					}
					throw e;
				}
				throw Error("group still exists");
			});
		}
		async function Ne() {
			let e = {
				username: j.value.username,
				password: j.value.password,
				group_id: Number(j.value.group_id)
			};
			j.value.password = "", await Ce(async () => {
				let t = wl(await Se(window.gfsAdminAPI.createUser(e)), {
					username: e.username,
					role: "user",
					status: "active",
					group: { id: e.group_id }
				});
				_.value = [t, ..._.value.filter((e) => e.id !== t.id)], j.value = {
					username: "",
					password: "",
					group_id: ""
				};
			}), e.password = "";
		}
		async function Pe(e) {
			let t = e.status === "active" ? "disabled" : "active", n = {
				id: e.id,
				username: e.username,
				role: e.role,
				status: t,
				group: { id: e.group.id }
			};
			await Ce(async () => Te(wl(await Se(window.gfsAdminAPI.setUserStatus(e.id, t)), n)), async () => {
				Te(wl({ user: await U(e.id) }, n));
			});
		}
		async function W(e, t) {
			if (!t || Number(t) === e.group.id) return;
			let n = {
				id: e.id,
				username: e.username,
				role: e.role,
				status: e.status,
				group: { id: Number(t) }
			};
			await Ce(async () => Te(wl(await Se(window.gfsAdminAPI.setUserGroup(e.id, Number(t))), n)), async () => {
				Te(wl({ user: await U(e.id) }, n));
			});
		}
		async function Fe(e) {
			let t = M;
			v.value = e, y.value = null;
			try {
				let n = Tl(await window.gfsAdminAPI.getOverride(e.id), { user_id: e.id });
				if (t !== M || v.value?.id !== e.id) return;
				ne.value = se(), Ie(n);
			} catch {
				t === M && v.value?.id === e.id && (c.value = !0);
			}
		}
		function Ie(e) {
			v.value?.id === e.user_id && (y.value = e, rl.forEach((t) => {
				ne.value.capabilities[t] = e.capabilities[t] === null ? "" : String(e.capabilities[t]);
			}), il.forEach((t) => {
				ne.value.numeric_limits[t] = e.numeric_limits[t] === null ? "" : String(e.numeric_limits[t]);
			}));
		}
		async function Le() {
			let e = v.value, t = y.value;
			if (!e || !t) return;
			let n = Object.fromEntries(rl.map((e) => [e, ne.value.capabilities[e] === "" ? null : ne.value.capabilities[e] === "true"])), r = Object.fromEntries(il.map((e) => [e, ne.value.numeric_limits[e] === "" ? null : Number(ne.value.numeric_limits[e])]));
			if (Object.values(r).some((e) => e !== null && (!Number.isSafeInteger(e) || e < 0))) {
				P("error", N.value.error);
				return;
			}
			let i = {
				user_id: e.id,
				policy_version: t.policy_version + 1,
				capabilities: n,
				numeric_limits: r
			};
			await Ce(async () => Ie(Tl(await Se(window.gfsAdminAPI.replaceOverride(e.id, {
				expected_policy_version: t.policy_version,
				capabilities: n,
				numeric_limits: r
			})), i)), async () => Ie(Tl(await Se(window.gfsAdminAPI.getOverride(e.id)), i)));
		}
		async function Re() {
			let e = v.value, t = y.value;
			if (!e || !t) return;
			let n = {
				user_id: e.id,
				capabilities: Object.fromEntries(rl.map((e) => [e, null])),
				numeric_limits: Object.fromEntries(il.map((e) => [e, null]))
			}, r = (e) => {
				let r = Tl(e, n);
				if (r.policy_version <= t.policy_version) throw Error("override version did not advance");
				Ie(r);
			};
			await Ce(async () => r(await Se(window.gfsAdminAPI.clearOverride(e.id))), async () => r(await Se(window.gfsAdminAPI.getOverride(e.id))));
		}
		function ze() {
			j.value.password = "";
		}
		En([go, n], ze, { flush: "sync" }), nr(() => window.addEventListener("pagehide", ze)), rr(() => window.removeEventListener("pagehide", ze));
		function Be(e) {
			let t = e.detail ?? {};
			i.value = !!t.authenticated, a.value = i.value && t.role === "admin", F(), a.value && _e();
		}
		function Ve(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		return nr(() => {
			window.addEventListener("gfs:session", Be), window.addEventListener("gfs:locale", Ve), document.getElementById("app-view")?.hidden === !1 && (i.value = !0, a.value = document.body.dataset.role === "admin", a.value && _e());
		}), rr(() => {
			F(), window.removeEventListener("gfs:session", Be), window.removeEventListener("gfs:locale", Ve);
		}), (e, i) => a.value ? (Y(), X("section", tu, [
			Z("header", nu, [Z("h2", ru, z(t.value === "en" ? "Administration" : "系统管理"), 1), Z("button", {
				class: "button button-quiet",
				type: "button",
				disabled: o.value || s.value,
				onClick: _e
			}, z(N.value.refresh), 9, iu)]),
			O.value ? (Y(), X("p", {
				key: 0,
				class: le(["status-line", { error: k.value === "error" }]),
				role: "status"
			}, z(O.value), 3)) : Q("", !0),
			c.value ? (Y(), X("p", au, z(N.value.error), 1)) : Q("", !0),
			l.value ? (Y(), X("p", ou, z(N.value.siteStats) + ": " + z(N.value.error), 1)) : Q("", !0),
			u.value ? (Y(), X("p", su, z(N.value.resources) + ": " + z(N.value.error), 1)) : Q("", !0),
			h.value ? (Y(), X("p", cu, z(N.value.indexing) + ": " + z(N.value.error), 1)) : Q("", !0),
			o.value && !_.value.length && !g.value.length ? (Y(), X("p", lu, z(N.value.loading), 1)) : Q("", !0),
			Z("nav", {
				class: "resource-views admin-tabs",
				"aria-label": N.value.title
			}, [(Y(), X(J, null, q(r, (e) => Z("button", {
				key: e,
				class: "button button-quiet",
				"data-tab": e,
				"aria-pressed": n.value === e,
				onClick: (t) => n.value = e
			}, z(e === "indexing" ? t.value === "en" ? "Settings" : "站点设置" : N.value[e]), 9, du)), 64))], 8, uu),
			p.value ? (Y(), X("section", {
				key: 6,
				hidden: n.value !== "siteStats",
				class: "admin-stats",
				"aria-label": N.value.siteStats
			}, [vi(Nl, {
				stats: p.value,
				locale: t.value
			}, null, 8, ["stats", "locale"])], 8, fu)) : Q("", !0),
			zt(go) === "admin" && n.value === "siteStats" ? (Y(), pi(eu, {
				key: zt(M),
				revision: B.value,
				locale: t.value
			}, null, 8, ["revision", "locale"])) : Q("", !0),
			Z("fieldset", {
				class: "admin-controls",
				disabled: s.value || o.value || d.value
			}, [
				Z("legend", mu, z(N.value.title), 1),
				m.value ? (Y(), X("section", {
					key: 0,
					hidden: n.value !== "indexing",
					class: "admin-card"
				}, [
					Z("h3", null, z(N.value.indexing), 1),
					Z("p", gu, z(N.value.indexingHint), 1),
					Z("div", _u, [Z("strong", null, z(m.value.enabled ? N.value.active : N.value.disabled), 1), Z("button", {
						class: "button button-secondary",
						type: "button",
						disabled: s.value || o.value || d.value,
						onClick: L
					}, z(m.value.enabled ? N.value.indexingDisable : N.value.indexingEnable), 9, vu)])
				], 8, hu)) : Q("", !0),
				Z("div", {
					class: "admin-grid",
					hidden: n.value !== "users" && n.value !== "groups"
				}, [Z("details", {
					class: "admin-card",
					hidden: n.value !== "users"
				}, [Z("summary", null, "＋ " + z(N.value.createUser), 1), Z("form", {
					class: "admin-form",
					onSubmit: Za(Ne, ["prevent"])
				}, [
					Z("label", null, [Z("span", null, z(N.value.username), 1), K(Z("input", {
						"onUpdate:modelValue": i[0] ||= (e) => j.value.username = e,
						required: "",
						maxlength: "191"
					}, null, 512), [[
						Va,
						j.value.username,
						void 0,
						{ trim: !0 }
					]])]),
					Z("label", null, [Z("span", null, z(N.value.password), 1), K(Z("input", {
						"onUpdate:modelValue": i[1] ||= (e) => j.value.password = e,
						type: "password",
						required: "",
						autocomplete: "new-password"
					}, null, 512), [[Va, j.value.password]])]),
					Z("label", null, [Z("span", null, z(N.value.group), 1), K(Z("select", {
						"onUpdate:modelValue": i[2] ||= (e) => j.value.group_id = e,
						required: ""
					}, [Z("option", xu, z(N.value.group), 1), (Y(!0), X(J, null, q(g.value, (e) => (Y(), X("option", {
						key: e.id,
						value: String(e.id)
					}, z(e.name), 9, Su))), 128))], 512), [[Wa, j.value.group_id]])]),
					Z("button", {
						class: "button button-primary",
						type: "submit",
						disabled: s.value || o.value
					}, z(N.value.create), 9, Cu)
				], 32)], 8, bu), Z("details", {
					class: "admin-card",
					hidden: n.value !== "groups"
				}, [Z("summary", null, "＋ " + z(N.value.newGroup), 1), Z("form", {
					class: "admin-form",
					onSubmit: Za(Ae, ["prevent"])
				}, [
					Z("label", null, [Z("span", null, z(N.value.name), 1), K(Z("input", {
						"onUpdate:modelValue": i[3] ||= (e) => A.value.name = e,
						required: "",
						maxlength: "255"
					}, null, 512), [[
						Va,
						A.value.name,
						void 0,
						{ trim: !0 }
					]])]),
					Z("label", null, [Z("span", null, z(N.value.status), 1), K(Z("select", { "onUpdate:modelValue": i[4] ||= (e) => A.value.status = e }, [Z("option", Tu, z(N.value.active), 1), Z("option", Eu, z(N.value.disabled), 1)], 512), [[Wa, A.value.status]])]),
					Z("div", Du, [(Y(!0), X(J, null, q(zt(rl), (e) => (Y(), X("label", { key: e }, [K(Z("input", {
						"onUpdate:modelValue": (t) => A.value.capabilities[e] = t,
						type: "checkbox"
					}, null, 8, Ou), [[Ha, A.value.capabilities[e]]]), Z("span", null, z(ie.value[e]), 1)]))), 128))]),
					Z("div", ku, [(Y(!0), X(J, null, q(zt(il), (e) => (Y(), X("label", { key: e }, [Z("span", null, z(ae.value[e]), 1), K(Z("input", {
						"onUpdate:modelValue": (t) => A.value.numeric_limits[e] = t,
						type: "number",
						min: "0"
					}, null, 8, Au), [[
						Va,
						A.value.numeric_limits[e],
						void 0,
						{ number: !0 }
					]])]))), 128))]),
					Z("button", {
						class: "button button-primary",
						type: "submit",
						disabled: s.value || o.value
					}, z(N.value.create), 9, ju)
				], 32)], 8, wu)], 8, yu),
				Z("section", {
					hidden: n.value !== "groups",
					class: "admin-card"
				}, [
					Z("div", Nu, [Z("h3", null, z(N.value.groups), 1), Z("span", null, z(g.value.length), 1)]),
					!g.value.length && !o.value ? (Y(), X("p", Pu, z(N.value.empty), 1)) : Q("", !0),
					Z("ul", Fu, [(Y(!0), X(J, null, q(g.value, (e) => (Y(), X("li", { key: e.id }, [Z("form", {
						class: "admin-group-row",
						onSubmit: Za((t) => je(e), ["prevent"])
					}, [Z("div", Lu, [Z("strong", null, z(e.name), 1), Z("small", null, "#" + z(e.id) + " · " + z(e.system_key || N.value.policy), 1)]), Z("details", null, [
						Z("summary", null, z(N.value.policy), 1),
						Z("div", Ru, [Z("label", null, [Z("span", null, z(N.value.name), 1), K(Z("input", {
							"onUpdate:modelValue": (t) => R(e).name = t,
							required: "",
							maxlength: "255"
						}, null, 8, zu), [[
							Va,
							R(e).name,
							void 0,
							{ trim: !0 }
						]])]), Z("label", null, [Z("span", null, z(N.value.status), 1), K(Z("select", { "onUpdate:modelValue": (t) => R(e).status = t }, [Z("option", Vu, z(N.value.active), 1), Z("option", Hu, z(N.value.disabled), 1)], 8, Bu), [[Wa, R(e).status]])])]),
						Z("div", Uu, [(Y(!0), X(J, null, q(zt(rl), (t) => (Y(), X("label", { key: t }, [K(Z("input", {
							"onUpdate:modelValue": (n) => R(e).capabilities[t] = n,
							type: "checkbox"
						}, null, 8, Wu), [[Ha, R(e).capabilities[t]]]), Z("span", null, z(ie.value[t]), 1)]))), 128))]),
						Z("div", Gu, [(Y(!0), X(J, null, q(zt(il), (t) => (Y(), X("label", { key: t }, [Z("span", null, z(ae.value[t]), 1), K(Z("input", {
							"onUpdate:modelValue": (n) => R(e).numeric_limits[t] = n,
							type: "number",
							min: "0"
						}, null, 8, Ku), [[
							Va,
							R(e).numeric_limits[t],
							void 0,
							{ number: !0 }
						]])]))), 128))]),
						Z("div", qu, [Z("button", {
							class: "button button-secondary",
							type: "submit",
							disabled: s.value || o.value
						}, z(N.value.save), 9, Ju), e.system_key ? (Y(), X("span", Xu, z(N.value.system), 1)) : (Y(), X("button", {
							key: 0,
							class: "button button-quiet",
							type: "button",
							disabled: s.value || o.value,
							onClick: (t) => Me(e)
						}, z(N.value.delete), 9, Yu))])
					])], 40, Iu)]))), 128))]),
					T.value ? (Y(), X("button", {
						key: 1,
						class: "button button-secondary",
						type: "button",
						disabled: s.value || o.value,
						onClick: ve
					}, z(N.value.more), 9, Zu)) : Q("", !0)
				], 8, Mu),
				Z("section", {
					hidden: n.value !== "resources",
					class: "admin-card admin-resources"
				}, [
					Z("div", $u, [Z("h3", null, z(N.value.resources), 1), Z("span", null, z(b.value.length), 1)]),
					!b.value.length && !o.value ? (Y(), X("p", ed, z(N.value.empty), 1)) : Q("", !0),
					Z("ul", td, [(Y(!0), X(J, null, q(b.value, (e) => (Y(), X("li", {
						key: e.resource.id,
						class: "admin-resource-row",
						"data-resource-id": e.resource.id
					}, [
						Z("div", rd, [Z("strong", null, z(e.resource.name), 1), Z("small", null, "#" + z(e.resource.id) + " · " + z(e.resource.type) + " · owner #" + z(e.owner_user_id), 1)]),
						Z("div", id, [
							Z("span", null, z(e.resource.title || e.resource.description || "—"), 1),
							Z("span", null, z(ye(e.resource.size_bytes)), 1),
							Z("span", null, z(e.resource.state === "active" ? N.value.active : N.value.recycled), 1),
							e.publication_state.active_block ? (Y(), X("span", ad, z(N.value.blocked) + ": " + z(e.publication_state.active_block.reason), 1)) : e.publication_state.publication ? (Y(), X("span", od, z(e.publication_state.publication.state === "active" ? N.value.publication : e.publication_state.publication.state === "hidden" ? N.value.hidden : N.value.unpublished), 1)) : (Y(), X("span", sd, z(N.value.noPublication), 1))
						]),
						e.publication_state.publication ? (Y(), X("small", cd, "Publication #" + z(e.publication_state.publication.id) + " · " + z(e.publication_state.publication.publisher) + " · " + z(e.publication_state.publication.public_id), 1)) : Q("", !0),
						Z("div", ld, [Z("button", {
							class: "button button-quiet",
							type: "button",
							"data-govern": "read",
							onClick: (t) => Oe(e)
						}, z(N.value.recheck), 9, ud), e.publication_state.active_block ? (Y(), X(J, { key: 0 }, [Z("button", {
							class: "button button-secondary",
							type: "button",
							"data-govern": "clear",
							onClick: (t) => ke(e, "clear")
						}, z(N.value.clearBlock), 9, dd), e.resource.state === "active" ? (Y(), X("button", {
							key: 0,
							class: "button button-secondary",
							type: "button",
							"data-govern": "clear-publish",
							onClick: (t) => ke(e, "clear-publish")
						}, z(N.value.clearPublish), 9, fd)) : Q("", !0)], 64)) : e.resource.state === "active" ? (Y(), X(J, { key: 1 }, [e.publication_state.publication ? (Y(), X(J, { key: 1 }, [
							e.publication_state.publication.state === "active" ? (Y(), X("button", {
								key: 0,
								class: "button button-secondary",
								type: "button",
								"data-govern": "hide",
								onClick: (t) => ke(e, "hide")
							}, z(N.value.hide), 9, md)) : Q("", !0),
							e.publication_state.publication.state === "hidden" ? (Y(), X("button", {
								key: 1,
								class: "button button-secondary",
								type: "button",
								"data-govern": "unhide",
								onClick: (t) => ke(e, "unhide")
							}, z(N.value.unhide), 9, hd)) : Q("", !0),
							e.publication_state.publication.state === "hidden" ? Q("", !0) : (Y(), X("button", {
								key: 2,
								class: "button button-secondary",
								type: "button",
								"data-govern": "rotate",
								onClick: (t) => ke(e, "rotate")
							}, z(N.value.rotate), 9, gd)),
							Z("form", {
								class: "admin-revoke",
								onSubmit: Za((t) => ke(e, "revoke"), ["prevent"])
							}, [Z("label", null, [Z("span", null, z(N.value.reason), 1), K(Z("input", {
								"onUpdate:modelValue": (t) => C.value[e.resource.id] = t,
								required: "",
								maxlength: "2048"
							}, null, 8, vd), [[Va, C.value[e.resource.id]]])]), Z("button", yd, z(N.value.revoke), 1)], 40, _d)
						], 64)) : (Y(), X("button", {
							key: 0,
							class: "button button-secondary",
							type: "button",
							"data-govern": "publish",
							onClick: (t) => ke(e, "publish")
						}, z(N.value.publish), 9, pd))], 64)) : Q("", !0)])
					], 8, nd))), 128))]),
					x.value ? (Y(), X("button", {
						key: 1,
						class: "button button-secondary",
						type: "button",
						disabled: s.value || o.value,
						onClick: he
					}, z(N.value.more), 9, bd)) : Q("", !0)
				], 8, Qu),
				Z("section", {
					hidden: n.value !== "users",
					class: "admin-card"
				}, [
					Z("div", Sd, [Z("h3", null, z(N.value.users), 1), Z("span", null, z(_.value.length), 1)]),
					!_.value.length && !o.value ? (Y(), X("p", Cd, z(N.value.empty), 1)) : Q("", !0),
					Z("ul", wd, [(Y(!0), X(J, null, q(_.value, (e) => (Y(), X("li", {
						key: e.id,
						class: "admin-user-row"
					}, [Z("div", Td, [Z("strong", null, z(e.username), 1), Z("small", null, "#" + z(e.id) + " · " + z(e.role) + " · " + z(e.status === "active" ? N.value.active : N.value.disabled), 1)]), Z("div", Ed, [
						Z("label", null, [Z("span", null, z(N.value.group), 1), Z("select", {
							value: String(e.group.id),
							disabled: s.value || o.value,
							onChange: (t) => W(e, t.target.value)
						}, [(Y(!0), X(J, null, q(g.value, (e) => (Y(), X("option", {
							key: e.id,
							value: String(e.id)
						}, z(e.name), 9, Od))), 128))], 40, Dd)]),
						Z("button", {
							class: "button button-quiet",
							type: "button",
							disabled: s.value || o.value,
							onClick: (t) => Pe(e)
						}, z(e.status === "active" ? N.value.disable : N.value.enable), 9, kd),
						Z("button", {
							class: "button button-secondary",
							type: "button",
							disabled: s.value || o.value,
							onClick: (t) => Fe(e)
						}, z(N.value.override), 9, Ad)
					])]))), 128))]),
					E.value ? (Y(), X("button", {
						key: 1,
						class: "button button-secondary",
						type: "button",
						disabled: s.value || o.value,
						onClick: V
					}, z(N.value.more), 9, jd)) : Q("", !0)
				], 8, xd),
				v.value && y.value ? (Y(), X("section", {
					key: 1,
					hidden: n.value !== "users",
					class: "admin-card"
				}, [
					Z("div", Nd, [Z("h3", null, z(N.value.override) + ": " + z(v.value.username), 1), Z("span", null, "v" + z(y.value.policy_version), 1)]),
					Z("p", Pd, z(t.value === "en" ? "Inherited values follow the group. Overrides apply only to this account." : "继承项随用户组策略变化，覆盖项只对该账号生效。"), 1),
					Z("h4", null, z(t.value === "en" ? "Permissions" : "功能权限"), 1),
					Z("div", Fd, [(Y(!0), X(J, null, q(zt(rl), (e) => (Y(), X("label", { key: e }, [Z("span", null, z(ie.value[e]), 1), K(Z("select", { "onUpdate:modelValue": (t) => ne.value.capabilities[e] = t }, [
						Z("option", Ld, z(N.value.inherit), 1),
						Z("option", Rd, z(N.value.active), 1),
						Z("option", zd, z(N.value.disabled), 1)
					], 8, Id), [[Wa, ne.value.capabilities[e]]])]))), 128))]),
					Z("h4", null, z(t.value === "en" ? "Quotas and bandwidth" : "配额与带宽"), 1),
					Z("div", Bd, [(Y(!0), X(J, null, q(zt(il), (e) => (Y(), X("label", { key: e }, [Z("span", null, z(ae.value[e]), 1), K(Z("input", {
						"onUpdate:modelValue": (t) => ne.value.numeric_limits[e] = t,
						type: "number",
						min: "0",
						placeholder: N.value.inherit
					}, null, 8, Vd), [[Va, ne.value.numeric_limits[e]]])]))), 128))]),
					Z("div", Hd, [Z("button", {
						class: "button button-primary",
						type: "button",
						disabled: s.value || o.value,
						onClick: Le
					}, z(N.value.saveOverride), 9, Ud), Z("button", {
						class: "button button-quiet",
						type: "button",
						disabled: s.value || o.value,
						onClick: Re
					}, z(N.value.clearOverride), 9, Wd)])
				], 8, Md)) : Q("", !0)
			], 8, pu)
		])) : Q("", !0);
	}
}), Kd = ["aria-label"], qd = ["onClick"], Jd = {
	key: 0,
	role: "status"
}, Yd = {
	key: 2,
	class: "destinations"
}, Xd = ["onClick"], Zd = ["disabled"], Qd = /* @__PURE__ */ Kn({
	__name: "FolderPicker",
	props: {
		root: {},
		locale: {},
		exclude: {}
	},
	emits: ["choose"],
	setup(e, { emit: t }) {
		let n = e, r = t, i = /* @__PURE__ */ G(), a = /* @__PURE__ */ G([]), o = /* @__PURE__ */ G([]), s = /* @__PURE__ */ G(!1), c = /* @__PURE__ */ G(!1), l = 0;
		async function u(e) {
			let t = e[e.length - 1].id, r = ++l;
			a.value = e, o.value = [], c.value = !1, s.value = !0;
			try {
				let i = Qc(await window.gfsLibraryAPI.listFolders(t), t);
				r === l && (o.value = i.filter((t) => t.id !== n.exclude && !e.some((e) => e.id === t.id)));
			} catch {
				r === l && (c.value = !0);
			} finally {
				r === l && (s.value = !1);
			}
		}
		function d() {
			l++, i.value?.close(), a.value = [], o.value = [];
		}
		return rr(d), (t, n) => (Y(), X(J, null, [Z("button", {
			class: "button button-quiet folder-choose",
			type: "button",
			onClick: n[0] ||= (t) => {
				i.value?.showModal(), u([e.root]);
			}
		}, z(e.locale === "en" ? "Browse folders" : "浏览目录"), 1), Z("dialog", {
			ref_key: "dialog",
			ref: i,
			class: "folder-browser",
			"aria-label": e.locale === "en" ? "Destination" : "目标目录",
			onCancel: Za(d, ["prevent"])
		}, [
			Z("h3", null, z(e.locale === "en" ? "Choose destination" : "选择目标目录"), 1),
			Z("nav", null, [(Y(!0), X(J, null, q(a.value, (t, n) => (Y(), X("button", {
				key: t.id,
				type: "button",
				class: "button button-quiet",
				onClick: (e) => u(a.value.slice(0, n + 1))
			}, z(n ? "› " : "") + z(t.name ?? (e.locale === "en" ? "Root" : "根目录")), 9, qd))), 128))]),
			s.value ? (Y(), X("p", Jd, z(e.locale === "en" ? "Loading…" : "正在加载…"), 1)) : c.value ? (Y(), X("button", {
				key: 1,
				type: "button",
				class: "button button-secondary",
				onClick: n[1] ||= (e) => u(a.value)
			}, z(e.locale === "en" ? "Load failed. Retry" : "加载失败，重试"), 1)) : (Y(), X("div", Yd, [(Y(!0), X(J, null, q(o.value, (e) => (Y(), X("button", {
				key: e.id,
				type: "button",
				class: "button button-quiet",
				onClick: (t) => u([...a.value, e])
			}, "› " + z(e.name), 9, Xd))), 128))])),
			Z("footer", null, [Z("button", {
				class: "button button-quiet",
				type: "button",
				onClick: d
			}, z(e.locale === "en" ? "Cancel" : "取消"), 1), Z("button", {
				class: "button button-primary",
				type: "button",
				disabled: s.value || c.value || !a.value.length,
				onClick: n[2] ||= (e) => {
					r("choose", a.value), d();
				}
			}, z(e.locale === "en" ? "Select this folder" : "选择此目录"), 9, Zd)])
		], 40, Kd)], 64));
	}
}), $d = {
	class: "library-panel",
	"aria-labelledby": "library-title"
}, ef = { class: "library-heading" }, tf = { id: "library-title" }, nf = ["disabled"], rf = ["aria-expanded"], af = ["aria-expanded"], of = ["aria-expanded"], sf = ["disabled"], cf = ["aria-label"], lf = [
	"aria-pressed",
	"disabled",
	"onClick"
], uf = ["disabled"], df = ["disabled"], ff = ["role"], pf = {
	key: 1,
	class: "status-line",
	role: "status"
}, mf = { class: "library-current" }, hf = ["aria-label"], gf = ["disabled"], _f = ["disabled", "onClick"], vf = ["disabled"], yf = ["hidden"], bf = ["disabled"], xf = ["value"], Sf = ["disabled"], Cf = ["hidden"], wf = {
	key: 0,
	class: "library-searchbox"
}, Tf = ["placeholder", "aria-label"], Ef = ["aria-label", "disabled"], Df = ["disabled"], Of = { value: "" }, kf = { value: "image" }, Af = { value: "file" }, jf = { value: "text" }, Mf = { value: null }, Nf = ["value"], Pf = { value: "" }, Ff = { value: "public" }, If = { value: "private" }, Lf = ["disabled"], Rf = ["disabled"], zf = ["hidden"], Bf = { id: "tag-manager-title" }, Vf = ["aria-label"], Hf = ["disabled"], Uf = {
	key: 0,
	class: "library-empty"
}, Wf = ["aria-label"], Gf = ["disabled", "onClick"], Kf = ["disabled", "onClick"], qf = ["disabled", "onClick"], Jf = {
	class: "library-resources",
	"aria-labelledby": "resource-list-title"
}, Yf = {
	class: "sr-only",
	id: "resource-list-title"
}, Xf = {
	key: 0,
	class: "active-filters"
}, Zf = ["disabled"], Qf = ["aria-label"], $f = [
	"aria-pressed",
	"disabled",
	"onClick"
], ep = ["hidden"], tp = ["disabled"], np = ["disabled", "hidden"], rp = ["hidden"], ip = {
	key: 1,
	class: "library-empty"
}, ap = ["disabled"], op = ["value"], sp = { key: 0 }, cp = ["disabled"], lp = ["value"], up = { key: 2 }, dp = ["value", "disabled"], fp = {
	key: 3,
	class: "batch-confirmation",
	role: "alert"
}, pp = ["disabled"], mp = {
	key: 3,
	class: "batch-results",
	"aria-live": "polite"
}, hp = ["data-state"], gp = { key: 0 }, _p = {
	key: 4,
	class: "file-columns",
	"aria-hidden": "true"
}, vp = ["disabled", "onClick"], yp = {
	key: 5,
	class: "status-line",
	role: "status"
}, bp = {
	key: 6,
	class: "status-line error",
	role: "alert"
}, xp = {
	key: 7,
	class: "library-empty"
}, Sp = ["onContextmenu"], Cp = { class: "resource-checkbox" }, wp = [
	"checked",
	"disabled",
	"onChange"
], Tp = { class: "sr-only" }, Ep = ["onSubmit"], Dp = ["onUpdate:modelValue"], Op = ["onUpdate:modelValue"], kp = { class: "wide" }, Ap = ["onUpdate:modelValue"], jp = ["onUpdate:modelValue"], Mp = ["value"], Np = { class: "wide" }, Pp = ["onUpdate:modelValue", "value"], Fp = { class: "wide resource-actions" }, Ip = ["disabled"], Lp = ["onClick"], Rp = { class: "resource-identity" }, zp = ["data-kind"], Bp = { key: 0 }, Vp = { class: "resource-facts" }, Hp = { class: "resource-actions" }, Up = ["href", "download"], Wp = ["onClick"], Gp = [
	"aria-label",
	"aria-expanded",
	"onClick"
], Kp = ["aria-label"], qp = ["disabled", "onClick"], Jp = ["disabled", "onClick"], Yp = {
	key: 0,
	role: "alert"
}, Xp = ["disabled", "onClick"], Zp = ["disabled"], Qp = { id: "publication-manager-title" }, $p = ["disabled"], em = {
	key: 0,
	role: "alert"
}, tm = {
	key: 1,
	class: "status-line",
	role: "status"
}, nm = {
	key: 0,
	class: "publication-block",
	role: "status"
}, rm = ["datetime"], im = {
	key: 1,
	class: "publication-state"
}, am = {
	key: 0,
	class: "publication-links"
}, om = ["href"], sm = ["href"], cm = { class: "publication-actions" }, lm = ["disabled"], um = ["disabled"], dm = ["disabled"], fm = {
	key: 2,
	class: "publication-private"
}, pm = ["disabled"], mm = /* @__PURE__ */ Kn({
	__name: "LibraryPanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(""), r = /* @__PURE__ */ G(null), i = /* @__PURE__ */ G();
		function a() {
			i.value && (i.value.open = !1);
		}
		let o = /* @__PURE__ */ G();
		function s(e) {
			n.value = n.value === e ? "" : e;
		}
		function c(e, t) {
			if (R.value.length || h.value || se.value === e) return;
			let n = t.currentTarget.closest("li"), i = n?.querySelector(".row-options"), a = n?.querySelector(".row-more");
			if (!i || !a) return;
			r.value = e, ce.value = null, a.focus({ preventScroll: !0 });
			let o = a.getBoundingClientRect();
			i.showModal(), i.style.setProperty("--menu-top", `${Math.max(8, Math.min(o.bottom + 4, innerHeight - i.offsetHeight - 8))}px`), i.style.setProperty("--menu-left", `${Math.max(8, o.right - i.offsetWidth)}px`);
		}
		function l() {
			document.querySelector(".row-options[open]")?.close(), r.value = null, ce.value = null;
		}
		En(go, () => {
			a(), l();
		});
		let u = /* @__PURE__ */ G(!1), d = /* @__PURE__ */ G(!1), f = /* @__PURE__ */ G(!1), p = /* @__PURE__ */ G("list"), m = [
			"list",
			"card",
			"gallery"
		], h = /* @__PURE__ */ G(!1), g = /* @__PURE__ */ G(null), _ = /* @__PURE__ */ G([]), v = /* @__PURE__ */ G([]), y = /* @__PURE__ */ G([]), b = $(() => Pc(y.value));
		function x(e) {
			return Ie(e), e[e.length - 1].id;
		}
		let S = /* @__PURE__ */ G([]), C = /* @__PURE__ */ G([]), w = /* @__PURE__ */ G(null), T = /* @__PURE__ */ G(!1), E = /* @__PURE__ */ G(""), ee = /* @__PURE__ */ G(""), D = /* @__PURE__ */ G(null), O = /* @__PURE__ */ G(""), k = /* @__PURE__ */ G(""), te = /* @__PURE__ */ G(""), A = /* @__PURE__ */ G(""), j = /* @__PURE__ */ G(""), ne = /* @__PURE__ */ G(""), M = /* @__PURE__ */ G(""), re = /* @__PURE__ */ G(null), N = /* @__PURE__ */ G(""), ie = /* @__PURE__ */ G(null), ae = /* @__PURE__ */ G(""), oe = /* @__PURE__ */ G(null), se = /* @__PURE__ */ G(null), ce = /* @__PURE__ */ G(null), P = /* @__PURE__ */ G([]), ue = /* @__PURE__ */ G([]), de = /* @__PURE__ */ G([]), F = /* @__PURE__ */ G(null), I = /* @__PURE__ */ G(null), fe = /* @__PURE__ */ G(!1), pe = /* @__PURE__ */ G([]), L = /* @__PURE__ */ wt(/* @__PURE__ */ new Map()), R = /* @__PURE__ */ G([]), me = /* @__PURE__ */ G("move"), he = /* @__PURE__ */ G(null), ge = /* @__PURE__ */ G([]), B = /* @__PURE__ */ G(!1), _e = /* @__PURE__ */ G([]), ve = /* @__PURE__ */ G([]), V = 0, ye = 0, be = 0, xe = 0, Se = !1, Ce = !1, we = /* @__PURE__ */ G({}), Te = $(() => {
			let e = we.value;
			return [
				e.query,
				e.type && U.value[e.type],
				e.tagID && (S.value.find((t) => t.id === e.tagID)?.name ?? `#${e.tagID}`),
				e.publication && (e.publication === "public" ? U.value.publicOnly : U.value.privateOnly),
				e.createdFrom && `≥ ${e.createdFrom}`,
				e.createdTo && `≤ ${e.createdTo}`
			].filter(Boolean).join(" · ");
		}), Ee = /* @__PURE__ */ G(!1), De = /* @__PURE__ */ G(""), H = $(() => _.value.at(-1) ?? g.value), Oe = $(() => C.value.filter((e) => R.value.includes(e.id))), ke = $(() => Oe.value.length > 0 && Oe.value.length <= 100 && !Oe.value.some((e) => P.value.includes(e.id)) && (me.value === "recycle" || me.value === "move" ? me.value === "recycle" || he.value !== null : ge.value.length > 0 && ge.value.length <= 100)), U = $(() => t.value === "en" ? {
			select: "Select",
			selectLoaded: "Select loaded items",
			clearSelection: "Clear selection",
			selected: "{count} selected (maximum 100 per batch)",
			batch: "Batch operation",
			move: "Move",
			add_tags: "Add tags",
			remove_tags: "Remove tags",
			runBatch: "Run batch",
			batchConfirm: "Recycle these {count} resources? Their publications and direct shares will be revoked.",
			success: "Succeeded",
			failedItem: "Failed",
			not_run: "Not executed",
			uncertainItem: "Result uncertain",
			batchFinished: "Batch finished. Review each result below.",
			view: "View",
			list: "List",
			card: "Cards",
			gallery: "Image gallery",
			image: "Images",
			previewFailed: "Image preview unavailable.",
			galleryHint: "Gallery uses the image filter. Original-image requests count towards traffic.",
			sequence: "02 / Private library",
			title: "Folders and resources",
			description: "Browse folders, edit metadata and tags, or move files to the recycle bin.",
			refresh: "Refresh",
			root: "Root",
			folders: "Folders",
			shareFolder: "Share current folder",
			resources: "Resources",
			emptyFolders: "No child folders.",
			emptyResources: "No matching resources.",
			createFolder: "Create folder",
			folderName: "Folder name",
			renameMove: "Rename or move current folder",
			saveFolder: "Save folder",
			parent: "Parent folder",
			search: "Search name, title, or description",
			type: "Type",
			allTypes: "All types",
			file: "File",
			text: "Text",
			tag: "Tag",
			allTags: "All tags",
			from: "Created from (UTC)",
			to: "Created to (UTC)",
			publicationFilter: "Publication",
			allPublications: "Any publication status",
			publicOnly: "Public",
			privateOnly: "Private",
			invalidFilters: "Check the creation dates and publication filter.",
			apply: "Apply",
			clear: "Clear",
			loadMore: "Load more",
			edit: "Edit",
			save: "Save",
			cancel: "Cancel",
			download: "Download",
			publication: "Publication",
			shares: "Shares",
			recycle: "Recycle",
			confirmRecycle: "Confirm recycle",
			name: "Name",
			resourceTitle: "Title",
			resourceDescription: "Description",
			destination: "Folder",
			selectedTags: "Tags",
			size: "Size",
			updated: "Updated",
			id: "Resource {id}",
			tagManager: "Tag manager",
			createTag: "Create tag",
			rename: "Rename",
			remove: "Delete",
			confirmRemove: "Confirm delete",
			noTags: "No tags.",
			loading: "Loading private library...",
			saved: "Changes saved.",
			created: "Created.",
			recycled: "Resource moved to the recycle bin.",
			removed: "Tag deleted.",
			failed: "The private-library request could not be completed.",
			uncertain: "The result could not be confirmed. Do not retry automatically; refresh before another mutation.",
			rootLocked: "The root folder cannot be renamed or moved.",
			publicationTitle: "Public publication",
			publicationNone: "This resource is private.",
			publicationLoading: "Loading publication state...",
			publish: "Publish",
			unpublish: "Unpublish",
			republish: "Republish",
			rotate: "Rotate public ID",
			active: "Public",
			unpublished: "Private / reusable ID",
			hidden: "Hidden by an administrator",
			blocked: "Publishing blocked",
			publisher: "Publisher",
			publishedAt: "Published",
			views: "Views",
			downloads: "Downloads",
			detailLink: "Public detail",
			rawLink: "Public file",
			publicationSaved: "Publication state updated."
		} : {
			select: "选择",
			selectLoaded: "全选已加载项",
			clearSelection: "清空选择",
			selected: "已选 {count} 项（每批最多 100 项）",
			batch: "批量操作",
			move: "移动",
			add_tags: "添加标签",
			remove_tags: "移除标签",
			runBatch: "执行批量操作",
			batchConfirm: "确认回收这 {count} 个资源？关联公开发布和直接分享将被撤销。",
			success: "成功",
			failedItem: "失败",
			not_run: "未执行",
			uncertainItem: "结果不确定",
			batchFinished: "批量操作结束，请查看逐项结果。",
			view: "视图",
			list: "列表",
			card: "卡片",
			gallery: "图片画廊",
			image: "图片",
			previewFailed: "图片预览不可用。",
			galleryHint: "画廊使用图片筛选；原图请求计入流量。",
			sequence: "02 / 私有资源库",
			title: "文件夹与资源",
			description: "浏览文件夹、编辑元数据和标签，或将文件移入回收站。",
			refresh: "刷新",
			root: "根目录",
			folders: "文件夹",
			shareFolder: "分享当前文件夹",
			resources: "资源",
			emptyFolders: "当前目录没有子文件夹。",
			emptyResources: "没有匹配的资源。",
			createFolder: "新建文件夹",
			folderName: "文件夹名称",
			renameMove: "重命名或移动当前文件夹",
			saveFolder: "保存文件夹",
			parent: "父文件夹",
			search: "搜索名称、标题或描述",
			type: "类型",
			allTypes: "全部类型",
			file: "文件",
			text: "文本",
			tag: "标签",
			allTags: "全部标签",
			from: "创建日期起（UTC）",
			to: "创建日期止（UTC）",
			publicationFilter: "公开状态",
			allPublications: "全部公开状态",
			publicOnly: "公开中",
			privateOnly: "非公开",
			invalidFilters: "请检查创建日期范围和公开状态。",
			apply: "应用",
			clear: "清除",
			loadMore: "加载更多",
			edit: "编辑",
			save: "保存",
			cancel: "取消",
			download: "下载",
			publication: "公开发布",
			shares: "分享",
			recycle: "回收",
			confirmRecycle: "确认回收",
			name: "名称",
			resourceTitle: "标题",
			resourceDescription: "描述",
			destination: "文件夹",
			selectedTags: "标签",
			size: "大小",
			updated: "更新时间",
			id: "资源 {id}",
			tagManager: "标签管理",
			createTag: "新建标签",
			rename: "重命名",
			remove: "删除",
			confirmRemove: "确认删除",
			noTags: "暂无标签。",
			loading: "正在读取私有资源库...",
			saved: "修改已保存。",
			created: "已创建。",
			recycled: "资源已移入回收站。",
			removed: "标签已删除。",
			failed: "无法完成私有资源库请求。",
			uncertain: "无法确认请求结果，请勿自动重试；再次操作前请先刷新。",
			rootLocked: "根目录不能重命名或移动。",
			publicationTitle: "公开发布",
			publicationNone: "该资源当前为私有状态。",
			publicationLoading: "正在读取发布状态...",
			publish: "发布",
			unpublish: "取消公开",
			republish: "恢复公开",
			rotate: "轮换公开 ID",
			active: "公开中",
			unpublished: "已取消公开 / ID 可恢复",
			hidden: "已被管理员隐藏",
			blocked: "已被管理员阻止发布",
			publisher: "发布者",
			publishedAt: "发布时间",
			views: "浏览",
			downloads: "下载",
			detailLink: "公开详情",
			rawLink: "公开文件",
			publicationSaved: "发布状态已更新。"
		});
		function Ae(e, t) {
			let n = e;
			for (let [e, r] of Object.entries(t)) n = n.replaceAll(`{${e}}`, String(r));
			return n;
		}
		function je(e) {
			return e < 1024 ? `${e} B` : e < 1048576 ? `${(e / 1024).toFixed(1)} KiB` : e < 1073741824 ? `${(e / 1048576).toFixed(1)} MiB` : `${(e / 1073741824).toFixed(1)} GiB`;
		}
		function Me(e) {
			return typeof e == "object" && e && "status" in e && Number.isInteger(e.status) ? Number(e.status) : 0;
		}
		function Ne(e) {
			return typeof e == "object" && e && "code" in e && typeof e.code == "string" ? e.code : "";
		}
		function Pe(e) {
			return Ne(e) !== "resource_mutation_busy" && ([
				0,
				502,
				503,
				504
			].includes(Me(e)) || Ne(e) === "response_contract_mismatch");
		}
		function W(e, t = "") {
			A.value = e, j.value = t;
		}
		function Fe(e) {
			h.value = e, window.dispatchEvent(new CustomEvent("gfs:library-busy", { detail: { busy: e } }));
		}
		function Ie(e) {
			let t = new Map(y.value.map((e) => [e.id, e]));
			for (let n of e) t.set(n.id, n);
			y.value = [...t.values()];
		}
		function Le() {
			H.value && window.dispatchEvent(new CustomEvent("gfs:library-context", { detail: {
				folderID: H.value.id,
				folders: y.value,
				tags: S.value
			} }));
		}
		function Re() {
			H.value && !d.value && (Le(), window.dispatchEvent(new CustomEvent("gfs:quick-upload", { detail: H.value.id })));
		}
		async function ze(e = !1, t = p.value) {
			if (!u.value || !H.value || f.value) return !1;
			let n = V, r = ++ye, i = e ? {
				...we.value,
				cursor: w.value ?? void 0
			} : {
				folderID: H.value.id,
				query: E.value || void 0,
				tagID: D.value ?? void 0,
				type: t === "gallery" ? "image" : ee.value || void 0,
				createdFrom: O.value || void 0,
				createdTo: k.value || void 0,
				publication: te.value || void 0
			}, a;
			try {
				a = nl(i);
			} catch {
				return De.value = "invalidFilters", !1;
			}
			De.value = "", f.value = !0, e || (p.value = t, t === "gallery" && (ee.value = "image", C.value = []), dt(), w.value = null, T.value = !1, Ee.value = !1);
			try {
				let t = Yc(await window.gfsLibraryAPI.listResources(a), "active");
				if (!u.value || n !== V || r !== ye) return !1;
				if (e) {
					let e = new Set(C.value.map((e) => e.id));
					if (t.resources.some((t) => e.has(t.id))) throw Error("duplicate Resource page");
					C.value = [...C.value, ...t.resources];
				} else C.value = t.resources, F.value && (F.value = t.resources.find((e) => e.id === F.value?.id) ?? null, F.value || (xe++, I.value = null, fe.value = !1));
				return w.value = t.next_cursor, T.value = t.has_more, e || (we.value = i, Ee.value = i.type === "image"), window.dispatchEvent(new Event("gfs:resources-changed")), !0;
			} catch {
				return n === V && r === ye && (De.value = "failed"), !1;
			} finally {
				n === V && r === ye && (f.value = !1);
			}
		}
		function Be(e) {
			if (!(d.value || f.value || h.value)) {
				if (e === "gallery" && !Ee.value) return void ze(!1, e);
				p.value = e, e === "gallery" && (ee.value = "image");
			}
		}
		function Ve() {
			h.value || f.value || d.value || (E.value = "", ee.value = "", D.value = null, O.value = "", k.value = "", te.value = "", p.value === "gallery" && (p.value = "list"), ze());
		}
		async function He(e, t) {
			if (!u.value) return !1;
			dt();
			let n = V;
			l();
			let r = ++be;
			ye++, f.value = !1, d.value = !0, W("", "");
			try {
				let [i, a] = await Promise.all([window.gfsLibraryAPI.listFolders(e.id).then((t) => Qc(t, e.id)), window.gfsLibraryAPI.listTags().then(el)]);
				return !u.value || n !== V || r !== be || (_.value = t, v.value = i, S.value = a, C.value = [], xe++, F.value = null, I.value = null, fe.value = !1, w.value = null, T.value = !1, M.value = e.name ?? "", re.value = e.parent_id, Ie([
					e,
					...t,
					...i
				]), Le(), !await ze(!1)) ? !1 : (Se = !1, Ce = !1, P.value = [...ve.value], ue.value = [], de.value = [], !0);
			} catch {
				return n === V && r === be && W("error", U.value.failed), !1;
			} finally {
				n === V && r === be && (d.value = !1);
			}
		}
		async function Ue() {
			let e = V;
			d.value = !0, W("", "");
			try {
				let t = Zc(await window.gfsLibraryAPI.root());
				if (!u.value || e !== V) return;
				g.value = t, y.value = [t], _.value = [], await He(t, []);
			} catch {
				u.value && e === V && W("error", U.value.failed);
			} finally {
				e === V && (d.value = !1);
			}
		}
		async function We(e) {
			await He(e, [..._.value, e]);
		}
		async function Ge(e) {
			let t = e < 0 ? g.value : _.value[e];
			t && await He(t, e < 0 ? [] : _.value.slice(0, e + 1));
		}
		async function Ke() {
			if (!H.value || h.value || Se) return;
			let e = V;
			Fe(!0);
			try {
				let t = Xc(await window.gfsLibraryAPI.createFolder({
					name: ne.value,
					parent_id: H.value.id
				}));
				if (!u.value || e !== V) return;
				ne.value = "", n.value = "", Ie([t]), await He(H.value, [..._.value]), W("success", U.value.created);
			} catch (t) {
				if (!u.value || e !== V) return;
				Pe(t) ? (Se = !0, W("uncertain", U.value.uncertain)) : W("error", U.value.failed);
			} finally {
				e === V && Fe(!1);
			}
		}
		async function qe() {
			if (!H.value || H.value.parent_id === null || re.value === null || h.value || de.value.includes(H.value.id)) return;
			let e = H.value, t = {
				name: M.value,
				parent_id: re.value
			}, n = V;
			Fe(!0);
			try {
				if (Xc(await window.gfsLibraryAPI.replaceFolder(e.id, t), e.id), !u.value || n !== V) return;
				M.value = "", await Ue(), W("success", U.value.saved);
			} catch (r) {
				if (!u.value || n !== V) return;
				if (Pe(r)) {
					try {
						let n = Xc(await window.gfsLibraryAPI.getFolder(e.id), e.id);
						if (n.name === t.name && n.parent_id === t.parent_id) {
							await Ue(), W("success", U.value.saved);
							return;
						}
					} catch {}
					de.value = [.../* @__PURE__ */ new Set([...de.value, e.id])], W("uncertain", U.value.uncertain);
				} else W("error", U.value.failed);
			} finally {
				n === V && Fe(!1);
			}
		}
		async function Je() {
			if (h.value || Ce) return;
			let e = V;
			Fe(!0);
			try {
				let t = $c(await window.gfsLibraryAPI.createTag({ name: N.value }));
				if (!u.value || e !== V) return;
				N.value = "", S.value = [...S.value, t], Le(), W("success", U.value.created);
			} catch (t) {
				if (!u.value || e !== V) return;
				Pe(t) ? (Ce = !0, W("uncertain", U.value.uncertain)) : W("error", U.value.failed);
			} finally {
				e === V && Fe(!1);
			}
		}
		function Ye(e) {
			ie.value = e.id, ae.value = e.name, oe.value = null;
		}
		async function Xe(e) {
			if (h.value || ue.value.includes(e.id)) return;
			let t = ae.value, n = V;
			Fe(!0);
			try {
				let r = $c(await window.gfsLibraryAPI.replaceTag(e.id, { name: t }), e.id);
				if (!u.value || n !== V) return;
				ie.value = null, S.value = S.value.map((t) => t.id === e.id ? r : t), Le(), await ze(!1), W("success", U.value.saved);
			} catch (r) {
				if (!u.value || n !== V) return;
				if (Pe(r)) {
					try {
						if ($c(await window.gfsLibraryAPI.getTag(e.id), e.id).name === t) {
							ie.value = null, S.value = el(await window.gfsLibraryAPI.listTags()), Le(), W("success", U.value.saved);
							return;
						}
					} catch {}
					ue.value = [.../* @__PURE__ */ new Set([...ue.value, e.id])], W("uncertain", U.value.uncertain);
				} else W("error", U.value.failed);
			} finally {
				n === V && Fe(!1);
			}
		}
		async function Ze(e) {
			if (oe.value !== e.id) {
				oe.value = e.id;
				return;
			}
			oe.value = null;
			let t = V;
			ue.value = [.../* @__PURE__ */ new Set([...ue.value, e.id])], Fe(!0);
			let n = () => {
				ue.value = ue.value.filter((t) => t !== e.id);
				for (let t of L.values()) t.tag_ids = t.tag_ids.filter((t) => t !== e.id);
				D.value === e.id && (D.value = null), S.value = S.value.filter((t) => t.id !== e.id), Le();
			};
			try {
				if (tl(await window.gfsLibraryAPI.deleteTag(e.id), e.id), !u.value || t !== V) return;
				n(), await ze(!1), W("success", U.value.removed);
			} catch (r) {
				if (!u.value || t !== V) return;
				if (Me(r) === 404 || Ne(r) === "not_found") {
					n(), await ze(!1), W("success", U.value.removed);
					return;
				}
				if (Pe(r)) {
					try {
						await window.gfsLibraryAPI.getTag(e.id);
					} catch (e) {
						if (Me(e) === 404 || Ne(e) === "not_found") {
							n(), await ze(!1), W("success", U.value.removed);
							return;
						}
					}
					W("uncertain", U.value.uncertain);
				} else ue.value = ue.value.filter((t) => t !== e.id), W("error", U.value.failed);
			} finally {
				t === V && Fe(!1);
			}
		}
		function Qe(e) {
			l(), se.value = e.id, cn(() => document.querySelector(".resource-editor input")?.focus()), ce.value = null, L.set(e.id, {
				folder_id: e.folder_id,
				name: e.name,
				title: e.title,
				description: e.description,
				tag_ids: [...e.tag_ids]
			});
		}
		function $e(e) {
			return window.gfsLibraryAPI.downloadURL(e);
		}
		function et(e) {
			window.gfsLibraryAPI.openShares(e);
		}
		function tt() {
			H.value && window.gfsLibraryAPI.openFolderShares(H.value);
		}
		async function nt(e) {
			if (h.value) return;
			l();
			let t = V, n = ++xe;
			F.value = e, cn(() => o.value?.showModal()), I.value = null, fe.value = !0;
			try {
				let r = zo(await window.gfsLibraryAPI.getPublication(e.id), e.id);
				if (!u.value || t !== V || n !== xe || F.value?.id !== e.id) return;
				I.value = r, pe.value = pe.value.filter((t) => t !== e.id);
			} catch {
				u.value && t === V && n === xe && F.value?.id === e.id && W("error", U.value.failed);
			} finally {
				t === V && n === xe && F.value?.id === e.id && (fe.value = !1);
			}
		}
		function rt(e, t, n) {
			let r = t.publication, i = n.publication;
			if (e === "publish") return r === null && t.active_block === null && i?.state === "active" && i.view_count === 0 && i.download_count === 0 && n.active_block === null;
			if (!r || !i || i.id !== r.id) return !1;
			let a = i.public_id === r.public_id && i.publisher === r.publisher && i.view_count >= r.view_count && i.download_count >= r.download_count && i.published_at === r.published_at;
			return e === "unpublish" ? r.state === "active" && i.state === "unpublished" && a : e === "republish" ? r.state === "unpublished" && i.state === "active" && a : (r.state === "active" || r.state === "unpublished") && i.public_id !== r.public_id && i.state === r.state && i.publisher === r.publisher && i.view_count >= r.view_count && i.download_count >= r.download_count && i.published_at === r.published_at;
		}
		function it(e) {
			return e === "active" ? U.value.active : e === "unpublished" ? U.value.unpublished : U.value.hidden;
		}
		function at() {
			let e = I.value?.publication;
			if (!e || !F.value) return "";
			let t = F.value.name;
			return `/u/${e.public_id}/${t === "." || t === ".." ? "file" : encodeURIComponent(t)}`;
		}
		function ot(e) {
			C.value = C.value.filter((t) => t.id !== e), R.value.includes(e) && (R.value = R.value.filter((t) => t !== e), B.value = !1), ce.value === e && (ce.value = null), F.value?.id === e && (xe++, F.value = null, I.value = null, fe.value = !1);
		}
		function st(e) {
			let t = e.publication?.state === "active" ? "public" : "private";
			we.value.publication && we.value.publication !== t ? ot(e.resource_id) : I.value = e;
		}
		async function ct(e) {
			let t = F.value, n = I.value;
			if (!t || !n || h.value || pe.value.includes(t.id)) return;
			let r = V, i = n.publication?.id;
			Fe(!0);
			try {
				let a = e === "publish" ? await window.gfsLibraryAPI.publish(t.id) : e === "unpublish" && i ? await window.gfsLibraryAPI.unpublish(i) : e === "republish" && i ? await window.gfsLibraryAPI.republish(i) : e === "rotate" && i ? await window.gfsLibraryAPI.rotatePublication(i) : null;
				if (a === null) throw Error("invalid Publication action");
				let o;
				try {
					o = zo(a, t.id);
				} catch {
					throw {
						status: 200,
						code: "response_contract_mismatch"
					};
				}
				if (!rt(e, n, o)) throw {
					status: 200,
					code: "response_contract_mismatch"
				};
				if (!u.value || r !== V || F.value?.id !== t.id) return;
				st(o), W("success", U.value.publicationSaved);
			} catch (i) {
				if (!u.value || r !== V || F.value?.id !== t.id) return;
				if (Pe(i) || Me(i) === 500) {
					try {
						let i = zo(await window.gfsLibraryAPI.getPublication(t.id), t.id);
						if (!u.value || r !== V || F.value?.id !== t.id) return;
						if (st(i), rt(e, n, i)) {
							W("success", U.value.publicationSaved);
							return;
						}
					} catch {}
					if (!u.value || r !== V) return;
					pe.value = [.../* @__PURE__ */ new Set([...pe.value, t.id])], W("uncertain", U.value.uncertain);
				} else {
					if (Me(i) === 409) {
						try {
							let e = zo(await window.gfsLibraryAPI.getPublication(t.id), t.id);
							u.value && r === V && F.value?.id === t.id && st(e);
						} catch {}
						if (!u.value || r !== V) return;
					}
					W("error", U.value.failed);
				}
			} finally {
				r === V && Fe(!1);
			}
		}
		async function lt(e) {
			let t = L.get(e.id);
			if (!t || h.value || P.value.includes(e.id)) return;
			let n = {
				...t,
				tag_ids: [...t.tag_ids].sort((e, t) => e - t)
			}, r = V;
			Fe(!0);
			try {
				if (Jc(await window.gfsLibraryAPI.replaceResource(e.id, n), e.id, "active"), !u.value || r !== V) return;
				se.value = null, L.delete(e.id), await ze(!1), W("success", U.value.saved);
			} catch (t) {
				if (!u.value || r !== V) return;
				if (Pe(t)) {
					try {
						let t = Jc(await window.gfsLibraryAPI.getResource(e.id), e.id, "active");
						if (t.folder_id === n.folder_id && t.name === n.name && t.title === n.title && t.description === n.description && t.tag_ids.join() === n.tag_ids.join()) {
							se.value = null, L.delete(e.id), await ze(!1), W("success", U.value.saved);
							return;
						}
					} catch {}
					P.value = [.../* @__PURE__ */ new Set([...P.value, e.id])], W("uncertain", U.value.uncertain);
				} else W("error", U.value.failed);
			} finally {
				r === V && Fe(!1);
			}
		}
		async function ut(e) {
			if (h.value || P.value.includes(e.id)) return;
			if (ce.value !== e.id) {
				ce.value = e.id, se.value = null;
				return;
			}
			l();
			let t = V, n = () => {
				ot(e.id), window.dispatchEvent(new Event("gfs:recycle-changed"));
			};
			Fe(!0);
			try {
				if (await window.gfsLibraryAPI.recycle(e.id), !u.value || t !== V) return;
				n(), window.dispatchEvent(new Event("gfs:resources-changed")), W("success", U.value.recycled);
			} catch (r) {
				if (!u.value || t !== V) return;
				if (Pe(r) || Me(r) === 409) {
					try {
						let r = Jc(await window.gfsLibraryAPI.getResource(e.id), e.id);
						if (!u.value || t !== V) return;
						if (r.state === "recycled") {
							n(), W("success", U.value.recycled);
							return;
						}
						P.value = P.value.filter((t) => t !== e.id);
					} catch (r) {
						if (!u.value || t !== V) return;
						if (Me(r) === 404 || Ne(r) === "not_found") {
							n(), W("success", U.value.recycled);
							return;
						}
						P.value = [.../* @__PURE__ */ new Set([...P.value, e.id])];
					}
					W("uncertain", U.value.uncertain);
				} else W("error", U.value.failed);
			} finally {
				t === V && Fe(!1);
			}
		}
		function dt() {
			R.value = [], B.value = !1;
		}
		function ft(e, t) {
			h.value || (r.value = null, ce.value = null, R.value = t ? [.../* @__PURE__ */ new Set([...R.value, e])] : R.value.filter((t) => t !== e), B.value = !1);
		}
		async function pt() {
			if (!u.value || h.value || d.value || f.value || !ke.value) return;
			if (me.value === "recycle" && !B.value) {
				B.value = !0;
				return;
			}
			let e = [...Oe.value], t = me.value === "recycle" ? { action: "recycle" } : me.value === "move" ? {
				action: "move",
				folder_id: he.value
			} : {
				action: me.value,
				tag_ids: [...ge.value].sort((e, t) => e - t)
			}, n = V;
			B.value = !1, se.value = null, L.clear(), Fe(!0), _e.value = e.map(({ id: e, name: t }) => ({
				id: e,
				name: t,
				state: "not_run",
				code: ""
			}));
			try {
				if (await Ic(e, t, window.gfsLibraryAPI, () => u.value && n === V, (e) => {
					_e.value = e;
				}), !u.value || n !== V) return;
				for (let e of _e.value) e.state === "uncertain" && (ve.value = [.../* @__PURE__ */ new Set([...ve.value, e.id])], P.value = [.../* @__PURE__ */ new Set([...P.value, e.id])]), e.state === "success" && (R.value = R.value.filter((t) => t !== e.id), t.action === "recycle" || e.resource && e.resource.folder_id !== H.value?.id || e.resource && we.value.tagID !== void 0 && !e.resource.tag_ids.includes(we.value.tagID) ? C.value = C.value.filter((t) => t.id !== e.id) : e.resource && (C.value = C.value.map((t) => t.id === e.id ? e.resource : t)), F.value?.id === e.id && (xe++, F.value = null, I.value = null, fe.value = !1));
				window.dispatchEvent(new Event("gfs:resources-changed")), t.action === "recycle" && window.dispatchEvent(new Event("gfs:recycle-changed")), W(_e.value.some((e) => e.state === "uncertain") ? "uncertain" : _e.value.some((e) => e.state !== "success") ? "error" : "success", U.value.batchFinished);
			} finally {
				n === V && Fe(!1);
			}
		}
		function mt() {
			n.value = "", r.value = null, ne.value = "", N.value = "", ae.value = "", ie.value = null, oe.value = null, o.value?.close(), V++, ye++, be++, xe++, d.value = !1, f.value = !1, Ee.value = !1, De.value = "", we.value = {}, p.value = "list", ee.value = "", E.value = "", D.value = null, O.value = "", k.value = "", te.value = "", Fe(!1), g.value = null, _.value = [], v.value = [], y.value = [], S.value = [], C.value = [], w.value = null, T.value = !1, se.value = null, ce.value = null, P.value = [], dt(), _e.value = [], ve.value = [], me.value = "move", he.value = null, ge.value = [], ue.value = [], de.value = [], F.value = null, I.value = null, fe.value = !1, pe.value = [], L.clear(), Se = !1, Ce = !1, W("", "");
		}
		function ht(e) {
			u.value = !!e.detail?.authenticated, mt(), u.value && Ue();
		}
		function gt(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function _t(e) {
			let t = e.detail;
			!u.value || h.value || !H.value ? t?.reject?.() : He(H.value, [..._.value]).then((e) => e ? t?.resolve?.() : t?.reject?.());
		}
		function vt(e) {
			let t = e.detail?.resource;
			t && H.value?.id === t.folder_id && ze(!1);
		}
		return nr(() => {
			window.addEventListener("gfs:session", ht), window.addEventListener("gfs:locale", gt), window.addEventListener("gfs:library-refresh", _t), window.addEventListener("gfs:library-resource-restored", vt), document.getElementById("app-view")?.hidden === !1 && (u.value = !0, Ue());
		}), rr(() => {
			mt(), window.removeEventListener("gfs:session", ht), window.removeEventListener("gfs:locale", gt), window.removeEventListener("gfs:library-refresh", _t), window.removeEventListener("gfs:library-resource-restored", vt);
		}), (e, u) => (Y(), X("section", $d, [
			Z("header", ef, [
				Z("h1", tf, z(t.value === "en" ? "My files" : "我的文件"), 1),
				Z("button", {
					class: "button button-primary library-upload",
					disabled: !H.value || d.value,
					onClick: Re
				}, "↑ " + z(t.value === "en" ? "Upload" : "上传"), 9, nf),
				Z("button", {
					class: "button button-secondary folder-toggle",
					"aria-expanded": n.value === "folder",
					onClick: u[0] ||= (e) => s("folder")
				}, "＋ " + z(U.value.folders), 9, rf),
				Z("button", {
					class: "button button-quiet filter-toggle",
					"aria-expanded": n.value === "filters",
					onClick: u[1] ||= (e) => s("filters")
				}, z(t.value === "en" ? "Filters" : "筛选") + z(ee.value || D.value || te.value || O.value || k.value ? " •" : ""), 9, af),
				Z("button", {
					class: "button button-quiet tag-toggle",
					"aria-expanded": n.value === "tags",
					onClick: u[2] ||= (e) => s("tags")
				}, z(U.value.tagManager), 9, of),
				Z("button", {
					id: "refresh-button",
					class: "button button-quiet",
					type: "button",
					disabled: d.value || h.value || !H.value,
					onClick: u[3] ||= (e) => H.value && He(H.value, [..._.value])
				}, z(U.value.refresh), 9, sf),
				Z("details", {
					ref_key: "mobileTools",
					ref: i,
					class: "mobile-tools",
					onKeydown: u[7] ||= $a((e) => {
						a(), i.value?.querySelector("summary")?.focus();
					}, ["esc"]),
					onFocusout: u[8] ||= (e) => !i.value?.contains(e.relatedTarget) && a()
				}, [Z("summary", { "aria-label": t.value === "en" ? "More file tools" : "更多文件工具" }, "•••", 8, cf), Z("div", { onClick: a }, [
					(Y(), X(J, null, q(m, (e) => Z("button", {
						key: e,
						class: "button button-quiet",
						"aria-pressed": p.value === e,
						disabled: d.value || f.value || h.value,
						onClick: (t) => Be(e)
					}, z(U.value[e]), 9, lf)), 64)),
					Z("button", {
						class: "button button-quiet",
						onClick: u[4] ||= (e) => s("tags")
					}, z(U.value.tagManager), 1),
					Z("button", {
						class: "button button-quiet",
						disabled: d.value || h.value || !H.value,
						onClick: u[5] ||= (e) => H.value && He(H.value, [..._.value])
					}, z(U.value.refresh), 9, uf),
					Z("button", {
						class: "button button-quiet",
						disabled: h.value || d.value || f.value || !C.value.length,
						onClick: u[6] ||= (e) => {
							R.value = C.value.map((e) => e.id), B.value = !1;
						}
					}, z(U.value.selectLoaded), 9, df)
				])], 544)
			]),
			j.value ? (Y(), X("p", {
				key: 0,
				class: le(["status-line", { error: A.value === "error" || A.value === "uncertain" }]),
				role: A.value === "error" ? "alert" : "status"
			}, z(j.value), 11, ff)) : Q("", !0),
			d.value && !H.value ? (Y(), X("p", pf, z(U.value.loading), 1)) : H.value ? (Y(), X(J, { key: 2 }, [
				Z("div", mf, [Z("nav", {
					class: "library-trail",
					"aria-label": U.value.folders
				}, [Z("button", {
					type: "button",
					disabled: h.value,
					onClick: u[9] ||= (e) => Ge(-1)
				}, z(U.value.root), 9, gf), (Y(!0), X(J, null, q(_.value, (e, t) => (Y(), X("button", {
					key: e.id,
					type: "button",
					disabled: h.value,
					onClick: (e) => Ge(t)
				}, z(e.name), 9, _f))), 128))], 8, hf), Z("button", {
					class: "button button-secondary",
					type: "button",
					disabled: h.value,
					onClick: tt
				}, z(U.value.shareFolder), 9, vf)]),
				Z("div", {
					class: "library-folders",
					hidden: n.value !== "folder"
				}, [Z("form", {
					class: "compact-form",
					onSubmit: Za(Ke, ["prevent"])
				}, [
					Z("strong", null, z(U.value.createFolder), 1),
					Z("label", null, [Z("span", null, z(U.value.folderName), 1), K(Z("input", {
						"onUpdate:modelValue": u[10] ||= (e) => ne.value = e,
						required: "",
						maxlength: "255"
					}, null, 512), [[Va, ne.value]])]),
					Z("button", {
						class: "button button-secondary",
						type: "submit",
						disabled: h.value || zt(Se)
					}, z(U.value.createFolder), 9, bf)
				], 32), H.value.parent_id === null ? Q("", !0) : (Y(), X("form", {
					key: 0,
					class: "compact-form folder-edit-form",
					onSubmit: Za(qe, ["prevent"])
				}, [
					Z("strong", null, z(U.value.renameMove), 1),
					Z("label", null, [Z("span", null, z(U.value.folderName), 1), K(Z("input", {
						"onUpdate:modelValue": u[11] ||= (e) => M.value = e,
						required: "",
						maxlength: "255"
					}, null, 512), [[Va, M.value]])]),
					Z("label", null, [Z("span", null, z(U.value.parent), 1), K(Z("select", {
						"onUpdate:modelValue": u[12] ||= (e) => re.value = e,
						required: ""
					}, [(Y(!0), X(J, null, q(zt(Pc)(y.value, H.value.id), (e) => (Y(), X("option", {
						key: e.id,
						value: e.id
					}, z(e.path), 9, xf))), 128))], 512), [[
						Wa,
						re.value,
						void 0,
						{ number: !0 }
					]])]),
					g.value && !h.value ? (Y(), pi(Qd, {
						key: 0,
						root: g.value,
						locale: t.value,
						exclude: H.value.id,
						onChoose: u[13] ||= (e) => re.value = x(e)
					}, null, 8, [
						"root",
						"locale",
						"exclude"
					])) : Q("", !0),
					Z("button", {
						class: "button button-secondary",
						type: "submit",
						disabled: h.value || re.value === null || de.value.includes(H.value.id)
					}, z(U.value.saveFolder), 9, Sf)
				], 32))], 8, yf),
				Z("form", {
					id: "library-search",
					class: "library-filters",
					hidden: n.value !== "filters",
					onSubmit: u[20] ||= Za((e) => !h.value && !d.value && !f.value && ze(!1), ["prevent"])
				}, [
					(Y(), pi(zn, { to: "#search-slot" }, [zt(go) === "library" ? (Y(), X("div", wf, [K(Z("input", {
						form: "library-search",
						"onUpdate:modelValue": u[14] ||= (e) => E.value = e,
						type: "search",
						placeholder: t.value === "en" ? "Search files in this folder" : "搜索当前目录中的文件",
						"aria-label": U.value.search,
						maxlength: "255"
					}, null, 8, Tf), [[Va, E.value]]), Z("button", {
						form: "library-search",
						type: "submit",
						"aria-label": U.value.apply,
						disabled: d.value || f.value || h.value
					}, [...u[39] ||= [Z("svg", {
						viewBox: "0 0 24 24",
						"aria-hidden": "true"
					}, [Z("circle", {
						cx: "10",
						cy: "10",
						r: "7"
					}), Z("path", { d: "m15 15 6 6" })], -1)]], 8, Ef)])) : Q("", !0)])),
					Z("label", null, [Z("span", null, z(U.value.type), 1), K(Z("select", {
						"onUpdate:modelValue": u[15] ||= (e) => ee.value = e,
						disabled: p.value === "gallery" || f.value
					}, [
						Z("option", Of, z(U.value.allTypes), 1),
						Z("option", kf, z(U.value.image), 1),
						Z("option", Af, z(U.value.file), 1),
						Z("option", jf, z(U.value.text), 1)
					], 8, Df), [[Wa, ee.value]])]),
					Z("label", null, [Z("span", null, z(U.value.tag), 1), K(Z("select", { "onUpdate:modelValue": u[16] ||= (e) => D.value = e }, [Z("option", Mf, z(U.value.allTags), 1), (Y(!0), X(J, null, q(S.value, (e) => (Y(), X("option", {
						key: e.id,
						value: e.id
					}, z(e.name), 9, Nf))), 128))], 512), [[Wa, D.value]])]),
					Z("label", null, [Z("span", null, z(U.value.from), 1), K(Z("input", {
						"onUpdate:modelValue": u[17] ||= (e) => O.value = e,
						type: "date",
						min: "1970-01-01",
						max: "9998-12-31"
					}, null, 512), [[Va, O.value]])]),
					Z("label", null, [Z("span", null, z(U.value.to), 1), K(Z("input", {
						"onUpdate:modelValue": u[18] ||= (e) => k.value = e,
						type: "date",
						min: "1970-01-01",
						max: "9998-12-31"
					}, null, 512), [[Va, k.value]])]),
					Z("label", null, [Z("span", null, z(U.value.publicationFilter), 1), K(Z("select", { "onUpdate:modelValue": u[19] ||= (e) => te.value = e }, [
						Z("option", Pf, z(U.value.allPublications), 1),
						Z("option", Ff, z(U.value.publicOnly), 1),
						Z("option", If, z(U.value.privateOnly), 1)
					], 512), [[Wa, te.value]])]),
					Z("div", null, [Z("button", {
						class: "button button-secondary",
						type: "submit",
						disabled: d.value || f.value || h.value
					}, z(U.value.apply), 9, Lf), Z("button", {
						class: "button button-quiet",
						type: "button",
						disabled: d.value || f.value || h.value,
						onClick: Ve
					}, z(U.value.clear), 9, Rf)])
				], 40, Cf),
				Z("section", {
					hidden: n.value !== "tags",
					class: "tag-manager",
					"aria-labelledby": "tag-manager-title"
				}, [
					Z("h3", Bf, z(U.value.tagManager), 1),
					Z("form", { onSubmit: Za(Je, ["prevent"]) }, [K(Z("input", {
						"onUpdate:modelValue": u[21] ||= (e) => N.value = e,
						required: "",
						maxlength: "255",
						"aria-label": U.value.tag
					}, null, 8, Vf), [[Va, N.value]]), Z("button", {
						class: "button button-secondary",
						type: "submit",
						disabled: h.value || zt(Ce)
					}, z(U.value.createTag), 9, Hf)], 32),
					S.value.length ? Q("", !0) : (Y(), X("p", Uf, z(U.value.noTags), 1)),
					Z("ul", null, [(Y(!0), X(J, null, q(S.value, (e) => (Y(), X("li", { key: e.id }, [ie.value === e.id ? (Y(), X(J, { key: 0 }, [
						K(Z("input", {
							"onUpdate:modelValue": u[22] ||= (e) => ae.value = e,
							maxlength: "255",
							"aria-label": `${U.value.rename}: ${e.name}`
						}, null, 8, Wf), [[Va, ae.value]]),
						Z("button", {
							class: "button button-secondary",
							type: "button",
							disabled: h.value,
							onClick: (t) => Xe(e)
						}, z(U.value.save), 9, Gf),
						Z("button", {
							class: "button button-quiet",
							type: "button",
							onClick: u[23] ||= (e) => ie.value = null
						}, z(U.value.cancel), 1)
					], 64)) : (Y(), X(J, { key: 1 }, [
						Z("span", null, z(e.name), 1),
						Z("button", {
							class: "button button-quiet",
							type: "button",
							disabled: h.value || ue.value.includes(e.id),
							onClick: (t) => Ye(e)
						}, z(U.value.rename), 9, Kf),
						Z("button", {
							class: "button button-danger",
							type: "button",
							disabled: h.value || ue.value.includes(e.id),
							onClick: (t) => Ze(e)
						}, z(oe.value === e.id ? U.value.confirmRemove : U.value.remove), 9, qf)
					], 64))]))), 128))])
				], 8, zf),
				Z("section", Jf, [
					Z("h3", Yf, z(U.value.resources), 1),
					Te.value ? (Y(), X("div", Xf, [Si(z(t.value === "en" ? "Applied" : "已应用") + " · " + z(Te.value) + " ", 1), Z("button", {
						class: "button button-quiet",
						type: "button",
						disabled: d.value || f.value || h.value,
						onClick: Ve
					}, z(U.value.clear), 9, Zf)])) : Q("", !0),
					Z("div", { class: le(["library-tools", { selecting: R.value.length }]) }, [Z("div", {
						class: "resource-views",
						role: "group",
						"aria-label": U.value.view
					}, [(Y(), X(J, null, q(m, (e) => Z("button", {
						key: e,
						class: "button button-quiet",
						type: "button",
						"aria-pressed": p.value === e,
						disabled: d.value || f.value || h.value,
						onClick: (t) => Be(e)
					}, z(U.value[e]), 9, $f)), 64))], 8, Qf), Z("div", {
						class: "resource-selection",
						hidden: !C.value.length
					}, [
						Z("button", {
							class: "button button-quiet",
							type: "button",
							disabled: h.value || f.value || d.value,
							onClick: u[24] ||= (e) => {
								R.value = C.value.map((e) => e.id), B.value = !1;
							}
						}, z(U.value.selectLoaded), 9, tp),
						Z("button", {
							class: "button button-quiet",
							type: "button",
							disabled: h.value,
							onClick: dt,
							hidden: !R.value.length
						}, z(U.value.clearSelection), 9, np),
						Z("span", {
							hidden: !R.value.length,
							role: "status"
						}, z(Ae(U.value.selected, { count: R.value.length })), 9, rp)
					], 8, ep)], 2),
					p.value === "gallery" ? (Y(), X("p", ip, z(U.value.galleryHint), 1)) : Q("", !0),
					R.value.length ? (Y(), X("form", {
						key: 2,
						class: "resource-batch",
						onSubmit: Za(pt, ["prevent"])
					}, [
						Z("label", null, [Z("span", null, z(U.value.batch), 1), K(Z("select", {
							"onUpdate:modelValue": u[25] ||= (e) => me.value = e,
							disabled: h.value,
							onChange: u[26] ||= (e) => B.value = !1
						}, [(Y(), X(J, null, q([
							"move",
							"add_tags",
							"remove_tags",
							"recycle"
						], (e) => Z("option", {
							key: e,
							value: e
						}, z(U.value[e]), 9, op)), 64))], 40, ap), [[Wa, me.value]])]),
						me.value === "move" ? (Y(), X("label", sp, [Z("span", null, z(U.value.destination), 1), K(Z("select", {
							"onUpdate:modelValue": u[27] ||= (e) => he.value = e,
							disabled: h.value,
							required: ""
						}, [u[40] ||= Z("option", { value: null }, "—", -1), (Y(!0), X(J, null, q(b.value, (e) => (Y(), X("option", {
							key: e.id,
							value: e.id
						}, z(e.path), 9, lp))), 128))], 8, cp), [[Wa, he.value]])])) : Q("", !0),
						me.value === "move" && g.value && !h.value ? (Y(), pi(Qd, {
							key: 1,
							root: g.value,
							locale: t.value,
							onChoose: u[28] ||= (e) => he.value = x(e)
						}, null, 8, ["root", "locale"])) : Q("", !0),
						me.value === "add_tags" || me.value === "remove_tags" ? (Y(), X("fieldset", up, [Z("legend", null, z(U.value.selectedTags), 1), (Y(!0), X(J, null, q(S.value, (e) => (Y(), X("label", { key: e.id }, [K(Z("input", {
							"onUpdate:modelValue": u[29] ||= (e) => ge.value = e,
							type: "checkbox",
							value: e.id,
							disabled: h.value
						}, null, 8, dp), [[Ha, ge.value]]), Si(" " + z(e.name), 1)]))), 128))])) : Q("", !0),
						B.value ? (Y(), X("div", fp, [Z("p", null, z(Ae(U.value.batchConfirm, { count: Oe.value.length })), 1), Z("ul", null, [(Y(!0), X(J, null, q(Oe.value, (e) => (Y(), X("li", { key: e.id }, z(e.name) + " (#" + z(e.id) + ")", 1))), 128))])])) : Q("", !0),
						Z("button", {
							class: le(["button", me.value === "recycle" ? "button-danger" : "button-secondary"]),
							type: "submit",
							disabled: h.value || d.value || f.value || !ke.value
						}, z(B.value ? U.value.confirmRecycle : U.value.runBatch), 11, pp),
						B.value ? (Y(), X("button", {
							key: 4,
							class: "button button-quiet",
							type: "button",
							onClick: u[30] ||= (e) => B.value = !1
						}, z(U.value.cancel), 1)) : Q("", !0)
					], 32)) : Q("", !0),
					_e.value.length ? (Y(), X("ul", mp, [(Y(!0), X(J, null, q(_e.value, (e) => (Y(), X("li", {
						key: e.id,
						"data-state": e.state
					}, [Si(z(e.name) + " (#" + z(e.id) + "): " + z(e.state === "failed" ? U.value.failedItem : e.state === "uncertain" ? U.value.uncertainItem : U.value[e.state]) + " ", 1), e.code ? (Y(), X("code", gp, z(e.code), 1)) : Q("", !0)], 8, hp))), 128))])) : Q("", !0),
					p.value === "list" ? (Y(), X("div", _p, [
						u[41] ||= Z("span", null, null, -1),
						Z("span", null, z(U.value.name), 1),
						Z("span", null, z(t.value === "en" ? "Size" : "大小"), 1),
						Z("span", null, z(t.value === "en" ? "Modified" : "修改时间"), 1),
						Z("span", null, z(t.value === "en" ? "Actions" : "操作"), 1)
					])) : Q("", !0),
					Z("div", { class: le(["folder-grid", { "folder-rows": p.value === "list" }]) }, [(Y(!0), X(J, null, q(v.value, (e) => (Y(), X("button", {
						key: e.id,
						type: "button",
						disabled: h.value,
						onClick: (t) => We(e)
					}, [u[42] ||= Z("span", { "aria-hidden": "true" }, "/", -1), Z("strong", null, z(e.name), 1)], 8, vp))), 128))], 2),
					f.value ? (Y(), X("p", yp, z(U.value.loading), 1)) : De.value ? (Y(), X("p", bp, z(U.value[De.value]), 1)) : C.value.length ? Q("", !0) : (Y(), X("p", xp, z(U.value.emptyResources), 1)),
					C.value.length ? (Y(), X("ul", {
						key: 8,
						id: "resource-list",
						class: le(["library-list", `library-${p.value}`]),
						"aria-live": "polite"
					}, [(Y(!0), X(J, null, q(C.value, (e) => (Y(), X("li", {
						key: e.id,
						onContextmenu: (t) => {
							se.value !== e.id && !R.value.length && (t.preventDefault(), c(e.id, t));
						}
					}, [Z("label", Cp, [Z("input", {
						type: "checkbox",
						checked: R.value.includes(e.id),
						disabled: h.value || d.value || f.value,
						onChange: (t) => ft(e.id, t.target.checked)
					}, null, 40, wp), Z("span", Tp, z(U.value.select) + " " + z(e.name) + " #" + z(e.id), 1)]), se.value === e.id && L.get(e.id) ? (Y(), X("form", {
						key: 0,
						class: "resource-editor",
						onSubmit: Za((t) => lt(e), ["prevent"])
					}, [
						Z("label", null, [Z("span", null, z(U.value.name), 1), K(Z("input", {
							"onUpdate:modelValue": (t) => L.get(e.id).name = t,
							required: "",
							maxlength: "1024"
						}, null, 8, Dp), [[Va, L.get(e.id).name]])]),
						Z("label", null, [Z("span", null, z(U.value.resourceTitle), 1), K(Z("input", {
							"onUpdate:modelValue": (t) => L.get(e.id).title = t,
							maxlength: "255"
						}, null, 8, Op), [[Va, L.get(e.id).title]])]),
						Z("label", kp, [Z("span", null, z(U.value.resourceDescription), 1), K(Z("textarea", {
							"onUpdate:modelValue": (t) => L.get(e.id).description = t,
							maxlength: "4096",
							rows: "3"
						}, null, 8, Ap), [[Va, L.get(e.id).description]])]),
						Z("label", null, [Z("span", null, z(U.value.destination), 1), K(Z("select", {
							"onUpdate:modelValue": (t) => L.get(e.id).folder_id = t,
							required: ""
						}, [(Y(!0), X(J, null, q(b.value, (e) => (Y(), X("option", {
							key: e.id,
							value: e.id
						}, z(e.path), 9, Mp))), 128))], 8, jp), [[
							Wa,
							L.get(e.id).folder_id,
							void 0,
							{ number: !0 }
						]])]),
						g.value && !h.value ? (Y(), pi(Qd, {
							key: 0,
							root: g.value,
							locale: t.value,
							onChoose: (t) => L.get(e.id).folder_id = x(t)
						}, null, 8, [
							"root",
							"locale",
							"onChoose"
						])) : Q("", !0),
						Z("fieldset", Np, [Z("legend", null, z(U.value.selectedTags), 1), (Y(!0), X(J, null, q(S.value, (t) => (Y(), X("label", { key: t.id }, [K(Z("input", {
							"onUpdate:modelValue": (t) => L.get(e.id).tag_ids = t,
							type: "checkbox",
							value: t.id
						}, null, 8, Pp), [[Ha, L.get(e.id).tag_ids]]), Si(" " + z(t.name), 1)]))), 128))]),
						Z("div", Fp, [Z("button", {
							class: "button button-secondary",
							type: "submit",
							disabled: h.value
						}, z(U.value.save), 9, Ip), Z("button", {
							class: "button button-quiet",
							type: "button",
							onClick: (t) => {
								se.value = null, L.delete(e.id);
							}
						}, z(U.value.cancel), 9, Lp)])
					], 40, Ep)) : (Y(), X(J, { key: 1 }, [
						p.value === "gallery" && Ee.value ? (Y(), pi($o, {
							key: `${zt(V)}-${e.id}`,
							src: `/api/v1/resources/${e.id}/preview`,
							name: e.name,
							unavailable: U.value.previewFailed
						}, null, 8, [
							"src",
							"name",
							"unavailable"
						])) : Q("", !0),
						Z("div", Rp, [
							Z("span", {
								class: "file-symbol",
								"data-kind": Ee.value ? "image" : e.type,
								"aria-hidden": "true"
							}, z(Ee.value ? "IMG" : e.type === "text" ? "TXT" : e.name.match(/\.([a-z0-9]{1,4})$/i)?.[1].toUpperCase() || "FILE"), 9, zp),
							Z("strong", null, z(e.name), 1),
							e.title && e.title !== e.name ? (Y(), X("span", Bp, z(e.title), 1)) : Q("", !0)
						]),
						Z("div", Vp, [
							Z("span", null, z(je(e.size_bytes)), 1),
							Z("span", null, z(new Date(e.updated_at).toLocaleString(t.value)), 1),
							Z("span", null, z(e.tag_ids.map((e) => S.value.find((t) => t.id === e)?.name).filter(Boolean).join(", ")), 1)
						]),
						Z("div", Hp, [
							Z("a", {
								class: "button button-secondary",
								href: $e(e.id),
								download: e.name
							}, z(U.value.download), 9, Up),
							Z("button", {
								class: "button button-secondary",
								type: "button",
								onClick: (t) => et(e)
							}, z(U.value.shares), 9, Wp),
							Z("button", {
								class: "button row-more",
								"aria-label": `${t.value === "en" ? "More" : "更多操作"}: ${e.name}`,
								"aria-haspopup": "dialog",
								"aria-expanded": r.value === e.id,
								onClick: (t) => c(e.id, t)
							}, "•••", 8, Gp)
						]),
						Z("dialog", {
							class: "row-options",
							"aria-label": e.name,
							onClick: Za(l, ["self"]),
							onCancel: Za(l, ["prevent"])
						}, [
							Z("strong", null, z(e.name), 1),
							Z("small", null, z(Ae(U.value.id, { id: e.id })), 1),
							Z("button", {
								class: "button button-secondary publish-entry",
								disabled: h.value,
								onClick: (t) => nt(e)
							}, z(U.value.publicationTitle), 9, qp),
							Z("button", {
								class: "button button-quiet",
								type: "button",
								disabled: h.value || P.value.includes(e.id),
								onClick: (t) => Qe(e)
							}, z(U.value.edit), 9, Jp),
							ce.value === e.id ? (Y(), X("p", Yp, z(t.value === "en" ? "Recycling revokes the publication and direct shares." : "回收将撤销公开发布和该文件的直接分享。"), 1)) : Q("", !0),
							Z("button", {
								class: "button button-danger",
								type: "button",
								disabled: h.value || P.value.includes(e.id),
								onClick: (t) => ut(e)
							}, z(ce.value === e.id ? U.value.confirmRecycle : U.value.recycle), 9, Xp),
							Z("button", {
								class: "button button-quiet",
								type: "button",
								onClick: l
							}, z(U.value.cancel), 1)
						], 40, Kp)
					], 64))], 40, Sp))), 128))], 2)) : Q("", !0),
					T.value ? (Y(), X("button", {
						key: 9,
						id: "load-more-button",
						class: "button button-secondary library-more",
						type: "button",
						disabled: d.value || f.value || h.value,
						onClick: u[31] ||= (e) => ze(!0)
					}, z(U.value.loadMore), 9, Zp)) : Q("", !0)
				]),
				F.value ? (Y(), X("dialog", {
					key: 0,
					ref_key: "publicationDialog",
					ref: o,
					class: "publication-manager",
					"aria-labelledby": "publication-manager-title",
					onCancel: u[37] ||= (e) => h.value && e.preventDefault(),
					onClose: u[38] ||= (e) => F.value = null
				}, [
					Z("header", null, [Z("h3", Qp, z(U.value.publicationTitle) + " · " + z(F.value.name), 1), Z("button", {
						class: "button button-quiet",
						disabled: h.value,
						onClick: u[32] ||= (e) => o.value?.close()
					}, z(t.value === "en" ? "Close" : "关闭"), 9, $p)]),
					A.value === "error" || A.value === "uncertain" ? (Y(), X("p", em, z(j.value), 1)) : Q("", !0),
					fe.value ? (Y(), X("p", tm, z(U.value.publicationLoading), 1)) : F.value && I.value ? (Y(), X(J, { key: 2 }, [I.value.active_block ? (Y(), X("div", nm, [
						Z("strong", null, z(U.value.blocked), 1),
						Z("p", null, z(I.value.active_block.reason), 1),
						Z("time", { datetime: I.value.active_block.blocked_at }, z(new Date(I.value.active_block.blocked_at).toLocaleString(t.value)), 9, rm)
					])) : I.value.publication ? (Y(), X("div", im, [
						Z("div", null, [Z("strong", null, z(it(I.value.publication.state)), 1), Z("code", null, z(I.value.publication.public_id), 1)]),
						Z("dl", null, [
							Z("div", null, [Z("dt", null, z(U.value.publisher), 1), Z("dd", null, z(I.value.publication.publisher), 1)]),
							Z("div", null, [Z("dt", null, z(U.value.publishedAt), 1), Z("dd", null, z(new Date(I.value.publication.published_at).toLocaleString(t.value)), 1)]),
							Z("div", null, [Z("dt", null, z(U.value.views), 1), Z("dd", null, z(I.value.publication.view_count), 1)]),
							Z("div", null, [Z("dt", null, z(U.value.downloads), 1), Z("dd", null, z(I.value.publication.download_count), 1)])
						]),
						I.value.publication.state === "active" ? (Y(), X("div", am, [Z("a", {
							class: "button button-secondary",
							href: `/r/${I.value.publication.public_id}`
						}, z(U.value.detailLink), 9, om), Z("a", {
							class: "button button-secondary",
							href: at()
						}, z(U.value.rawLink), 9, sm)])) : Q("", !0),
						Z("div", cm, [
							I.value.publication.state === "active" ? (Y(), X("button", {
								key: 0,
								class: "button button-quiet",
								type: "button",
								disabled: h.value || pe.value.includes(F.value.id),
								onClick: u[33] ||= (e) => ct("unpublish")
							}, z(U.value.unpublish), 9, lm)) : Q("", !0),
							I.value.publication.state === "unpublished" ? (Y(), X("button", {
								key: 1,
								class: "button button-primary",
								type: "button",
								disabled: h.value || pe.value.includes(F.value.id),
								onClick: u[34] ||= (e) => ct("republish")
							}, z(U.value.republish), 9, um)) : Q("", !0),
							I.value.publication.state === "hidden" ? Q("", !0) : (Y(), X("button", {
								key: 2,
								class: "button button-quiet",
								type: "button",
								disabled: h.value || pe.value.includes(F.value.id),
								onClick: u[35] ||= (e) => ct("rotate")
							}, z(U.value.rotate), 9, dm))
						])
					])) : (Y(), X("div", fm, [Z("p", null, z(U.value.publicationNone) + " " + z(t.value === "en" ? "Publishing lets anyone download this file." : "发布后所有访客均可下载该文件。"), 1), Z("button", {
						class: "button button-primary",
						type: "button",
						disabled: h.value || pe.value.includes(F.value.id),
						onClick: u[36] ||= (e) => ct("publish")
					}, z(U.value.publish), 9, pm)]))], 64)) : Q("", !0)
				], 544)) : Q("", !0)
			], 64)) : Q("", !0)
		]));
	}
}), hm = {
	class: "recycle-panel",
	"aria-labelledby": "recycle-title"
}, gm = { class: "recycle-heading" }, _m = { class: "sequence" }, vm = { id: "recycle-title" }, ym = ["disabled"], bm = ["role"], xm = {
	key: 1,
	class: "status-line",
	role: "status"
}, Sm = {
	key: 2,
	class: "recycle-empty"
}, Cm = {
	key: 3,
	class: "recycle-list",
	"aria-live": "polite"
}, wm = { class: "recycle-name" }, Tm = { class: "recycle-actions" }, Em = [
	"aria-label",
	"disabled",
	"onClick"
], Dm = [
	"aria-label",
	"disabled",
	"onClick"
], Om = { id: "purge-title" }, km = ["disabled"], Am = ["disabled"], jm = /* @__PURE__ */ Kn({
	__name: "RecyclePanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G([]), o = /* @__PURE__ */ G(!1), s = /* @__PURE__ */ G(null), c = /* @__PURE__ */ G(null), l = /* @__PURE__ */ G(), u = $(() => a.value.find((e) => e.id === c.value)), d = /* @__PURE__ */ G([]), f = /* @__PURE__ */ G(null), p = /* @__PURE__ */ G(null), m = /* @__PURE__ */ G(""), h = 0, g = !1, _ = $(() => t.value === "en" ? {
			sequence: "03 / Recycle bin",
			title: "Recoverable files",
			description: "Restore before cleanup starts. Restoring a file does not publish it again.",
			refresh: "Refresh",
			loading: "Loading recycle bin...",
			empty: "The recycle bin is empty.",
			loadMore: "Load more",
			restore: "Restore",
			restoring: "Restoring...",
			purge: "Delete permanently",
			confirmPurge: "Confirm permanent deletion",
			purging: "Requesting deletion...",
			restored: "Resource restored.",
			purged: "Permanent deletion requested; background cleanup will remove the file.",
			uncertain: "The outcome is uncertain. Current server state was re-read; do not retry automatically.",
			conflict: "The resource changed concurrently. Current server state was re-read.",
			error: "The recycle bin request could not be completed.",
			size: "Size",
			updated: "Updated",
			id: "Resource {id}"
		} : {
			sequence: "03 / 回收站",
			title: "可恢复的文件",
			description: "请在清理开始前恢复文件。恢复后不会自动重新公开。",
			refresh: "刷新",
			loading: "正在读取回收站...",
			empty: "回收站为空。",
			loadMore: "加载更多",
			restore: "恢复",
			restoring: "正在恢复...",
			purge: "永久删除",
			confirmPurge: "确认永久删除",
			purging: "正在提交删除请求...",
			restored: "资源已恢复。",
			purged: "永久删除请求已提交，文件将由后台清理。",
			uncertain: "请求结果不确定，已重新读取服务端状态；请勿自动重试。",
			conflict: "资源已被并发修改，已重新读取服务端状态。",
			error: "无法完成回收站请求。",
			size: "大小",
			updated: "更新时间",
			id: "资源 {id}"
		});
		function v(e, t) {
			let n = e;
			for (let [e, r] of Object.entries(t)) n = n.replaceAll(`{${e}}`, String(r));
			return n;
		}
		function y(e) {
			return e < 1024 ? `${e} B` : e < 1048576 ? `${(e / 1024).toFixed(1)} KiB` : e < 1073741824 ? `${(e / 1048576).toFixed(1)} MiB` : `${(e / 1073741824).toFixed(1)} GiB`;
		}
		function b(e) {
			return new Date(e).toLocaleString(t.value);
		}
		function x(e) {
			return typeof e == "object" && e && "code" in e && typeof e.code == "string" ? e.code : "";
		}
		function S(e) {
			i.value = e, window.dispatchEvent(new CustomEvent("gfs:recycle-busy", { detail: { busy: e } }));
		}
		function C(e) {
			return typeof e == "object" && e && "status" in e && Number.isInteger(e.status) ? Number(e.status) : 0;
		}
		async function w(e = !1) {
			if (!n.value || i.value) return !1;
			if (r.value) return e || (g = !0), !1;
			let t = h, l = e ? s.value : null;
			c.value = null, r.value = !0, m.value = "";
			try {
				let r = Yc(await window.gfsRecycleAPI.list(l), "recycled");
				if (!n.value || t !== h) return !1;
				if (e) {
					let e = new Set(a.value.map((e) => e.id));
					if (r.resources.some((t) => e.has(t.id))) throw Error("duplicate recycled resource");
					a.value = [...a.value, ...r.resources];
				} else a.value = r.resources;
				return o.value = r.has_more, s.value = r.next_cursor, e || (d.value = []), !0;
			} catch {
				return n.value && t === h && (m.value = "error"), !1;
			} finally {
				t === h && (r.value = !1, g && n.value && !i.value && (g = !1, w(!1)));
			}
		}
		async function T(e, t, r) {
			d.value = [.../* @__PURE__ */ new Set([...d.value, e.id])], c.value = null;
			try {
				let i = Jc(await window.gfsRecycleAPI.get(e.id), e.id);
				if (!n.value || r !== h) return;
				i.state === "active" ? (a.value = a.value.filter((t) => t.id !== e.id), window.gfsRecycleAPI.refreshActive(i)) : a.value = a.value.map((e) => e.id === i.id ? i : e), m.value = t;
			} catch (i) {
				if (!n.value || r !== h) return;
				if (x(i) === "not_found" || C(i) === 404) {
					a.value = a.value.filter((t) => t.id !== e.id), m.value = t;
					return;
				}
				m.value = "error";
			}
		}
		async function E(e, t, o = !1) {
			if (i.value || r.value || d.value.includes(e.id)) return;
			if (t === "restore" && (c.value = null), t === "purge" && !o) {
				c.value = e.id, l.value?.showModal();
				return;
			}
			if (t === "purge" && e.id !== c.value) return;
			l.value?.close();
			let s = h;
			c.value = null, f.value = e.id, p.value = t, S(!0), m.value = "";
			try {
				if (t === "restore" ? await window.gfsRecycleAPI.restore(e.id) : await window.gfsRecycleAPI.purge(e.id), !n.value || s !== h) return;
				if (a.value = a.value.filter((t) => t.id !== e.id), m.value = t === "restore" ? "restored" : "purged", t === "restore") try {
					let t = Jc(await window.gfsRecycleAPI.get(e.id), e.id, "active");
					if (!n.value || s !== h) return;
					window.gfsRecycleAPI.refreshActive(t);
				} catch {}
			} catch (t) {
				if (!n.value || s !== h) return;
				let r = x(t);
				if (r === "resource_mutation_busy") {
					m.value = "error";
					return;
				}
				if (r === "service_unavailable" || r === "conflict" || r === "response_contract_mismatch" || [
					0,
					409,
					502,
					503,
					504
				].includes(C(t))) {
					await T(e, r === "conflict" || C(t) === 409 ? "conflict" : "uncertain", s);
					return;
				}
				m.value = "error";
			} finally {
				s === h && (f.value = null, p.value = null, S(!1), g && n.value && (g = !1, w(!1)));
			}
		}
		function ee() {
			l.value?.close(), h++, r.value = !1, S(!1), a.value = [], o.value = !1, s.value = null, c.value = null, d.value = [], f.value = null, p.value = null, m.value = "", g = !1;
		}
		function D(e) {
			n.value = !!e.detail?.authenticated, ee(), n.value && w();
		}
		function O(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function k() {
			n.value && (r.value || i.value ? g = !0 : w(!1));
		}
		return nr(() => {
			window.addEventListener("gfs:session", D), window.addEventListener("gfs:locale", O), window.addEventListener("gfs:recycle-changed", k), document.getElementById("app-view")?.hidden === !1 && (n.value = !0, w());
		}), rr(() => {
			ee(), window.removeEventListener("gfs:session", D), window.removeEventListener("gfs:locale", O), window.removeEventListener("gfs:recycle-changed", k);
		}), (e, n) => (Y(), X("section", hm, [
			Z("header", gm, [Z("div", null, [
				Z("p", _m, z(_.value.sequence), 1),
				Z("h2", vm, z(_.value.title), 1),
				Z("p", null, z(_.value.description), 1)
			]), Z("button", {
				class: "button button-quiet",
				type: "button",
				disabled: r.value || i.value,
				onClick: n[0] ||= (e) => w(!1)
			}, z(_.value.refresh), 9, ym)]),
			m.value ? (Y(), X("p", {
				key: 0,
				class: le(["status-line", { error: m.value === "error" || m.value === "uncertain" || m.value === "conflict" }]),
				role: m.value === "error" ? "alert" : "status"
			}, z(_.value[m.value]), 11, bm)) : Q("", !0),
			r.value && a.value.length === 0 ? (Y(), X("p", xm, z(_.value.loading), 1)) : !r.value && a.value.length === 0 ? (Y(), X("p", Sm, z(_.value.empty), 1)) : (Y(), X("ul", Cm, [(Y(!0), X(J, null, q(a.value, (e) => (Y(), X("li", { key: e.id }, [
				Z("div", wm, [Z("strong", null, z(e.name), 1), Z("code", null, z(v(_.value.id, { id: e.id })), 1)]),
				Z("dl", null, [Z("div", null, [Z("dt", null, z(_.value.size), 1), Z("dd", null, z(y(e.size_bytes)), 1)]), Z("div", null, [Z("dt", null, z(_.value.updated), 1), Z("dd", null, z(b(e.updated_at)), 1)])]),
				Z("div", Tm, [Z("button", {
					class: "button button-secondary",
					type: "button",
					"aria-label": `${_.value.restore}: ${e.name}`,
					disabled: i.value || r.value || d.value.includes(e.id),
					onClick: (t) => E(e, "restore")
				}, z(f.value === e.id && p.value === "restore" ? _.value.restoring : _.value.restore), 9, Em), Z("button", {
					class: "button button-danger",
					type: "button",
					"aria-label": `${c.value === e.id ? _.value.confirmPurge : _.value.purge}: ${e.name}`,
					disabled: i.value || r.value || d.value.includes(e.id),
					onClick: (t) => E(e, "purge")
				}, z(f.value === e.id && p.value === "purge" ? _.value.purging : c.value === e.id ? _.value.confirmPurge : _.value.purge), 9, Dm)])
			]))), 128))])),
			Z("dialog", {
				ref_key: "confirmation",
				ref: l,
				class: "danger-dialog",
				"aria-labelledby": "purge-title",
				onClose: n[3] ||= (e) => c.value = null
			}, [
				Z("h3", Om, z(_.value.confirmPurge), 1),
				Z("strong", null, z(u.value?.name), 1),
				Z("p", null, z(t.value === "en" ? "This file cannot be restored after deletion." : "删除后无法恢复该文件。"), 1),
				Z("button", {
					autofocus: "",
					class: "button button-quiet",
					onClick: n[1] ||= (e) => l.value?.close()
				}, z(t.value === "en" ? "Cancel" : "取消"), 1),
				Z("button", {
					class: "button button-danger",
					disabled: !u.value || i.value || r.value,
					onClick: n[2] ||= (e) => u.value && E(u.value, "purge", !0)
				}, z(_.value.confirmPurge), 9, km)
			], 544),
			o.value ? (Y(), X("button", {
				key: 4,
				class: "button button-secondary recycle-more",
				type: "button",
				disabled: r.value || i.value,
				onClick: n[4] ||= (e) => w(!0)
			}, z(_.value.loadMore), 9, Am)) : Q("", !0)
		]));
	}
}), Mm = /^gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/;
function Nm(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function Pm(e, t) {
	let n = Object.keys(e).sort();
	return n.length === t.length && n.every((e, n) => e === [...t].sort()[n]);
}
function Fm(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function Im(e) {
	return Number.isSafeInteger(e) && Number(e) >= 0;
}
function Lm(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function Rm(e, t = !1) {
	return t && e === null || typeof e == "string" && e.length > 0;
}
function zm(e, t, n, r) {
	return typeof e == "string" && e === `${r}/s/${t}${n}`;
}
function Bm(e) {
	return /^\/s\/(gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048])$/.exec(e)?.[1] ?? null;
}
function Vm(e, t, n = location.origin) {
	if (!Mm.test(t)) throw Error("invalid share metadata response");
	let r = Nm(e), i = Nm(r?.share);
	if (!r || !Pm(r, ["share"]) || !i || !Pm(i, [
		"target_type",
		"target_id",
		"name",
		"sharer_display_name",
		"created_at",
		"expires_at",
		"page_views",
		"consumed_downloads",
		"max_downloads",
		"remaining_downloads",
		"size_bytes",
		"type",
		"thumbnail_url",
		"download_url"
	]) || i.target_type !== "resource" && i.target_type !== "folder" || !Fm(i.target_id) || !Rm(i.name, i.target_type === "folder") || typeof i.sharer_display_name != "string" || i.sharer_display_name.length === 0 || !Lm(i.created_at) || !Lm(i.expires_at) || !Im(i.page_views) || !Im(i.consumed_downloads) || !(i.max_downloads === null || Fm(i.max_downloads)) || !(i.remaining_downloads === null || Im(i.remaining_downloads)) || i.max_downloads === null != (i.remaining_downloads === null)) throw Error("invalid share metadata response");
	if (i.target_type === "resource") {
		if (!Im(i.size_bytes) || i.type !== "file" && i.type !== "text" || !(i.thumbnail_url === null || zm(i.thumbnail_url, t, "/thumbnail", n)) || !zm(i.download_url, t, "/download", n)) throw Error("invalid share metadata response");
	} else if (i.size_bytes !== null || i.type !== null || i.thumbnail_url !== null || i.download_url !== null) throw Error("invalid share metadata response");
	return i;
}
function Hm(e, t) {
	let n = Nm(e);
	return n && Pm(n, ["folder_id", "name"]) && Fm(n.folder_id) && Rm(n.name, t) ? n : null;
}
function Um(e, t, n = location.origin) {
	if (!Mm.test(t)) throw Error("invalid share entries response");
	let r = Nm(e), i = Hm(r?.current_folder, !0), a = r?.parent_folder === null ? null : Hm(r?.parent_folder, !0);
	if (!r || !Pm(r, [
		"current_folder",
		"parent_folder",
		"folders",
		"files",
		"has_more",
		"next_cursor"
	]) || !i || r.parent_folder !== null && !a || !Array.isArray(r.folders) || !Array.isArray(r.files) || typeof r.has_more != "boolean" || !(r.next_cursor === null || typeof r.next_cursor == "string" && r.next_cursor.length > 0 && r.next_cursor.length <= 4096) || r.has_more !== (typeof r.next_cursor == "string")) throw Error("invalid share entries response");
	let o = r.folders.map((e) => Hm(e, !1));
	if (o.some((e) => e === null)) throw Error("invalid share entries response");
	for (let e of r.files) {
		let r = Nm(e);
		if (!r || !Pm(r, [
			"resource_id",
			"name",
			"size_bytes",
			"type",
			"thumbnail_url",
			"download_url"
		]) || !Fm(r.resource_id) || !Rm(r.name) || !Im(r.size_bytes) || r.type !== "file" && r.type !== "text" || !(r.thumbnail_url === null || zm(r.thumbnail_url, t, `/files/${r.resource_id}/thumbnail`, n)) || !zm(r.download_url, t, `/files/${r.resource_id}/download`, n)) throw Error("invalid share entries response");
	}
	return {
		...r,
		current_folder: i,
		parent_folder: a,
		folders: o,
		files: r.files
	};
}
function Wm(e, t) {
	let n = new URLSearchParams({ limit: "50" });
	return e !== null && n.set("folder_id", String(e)), t && n.set("cursor", t), n.toString().replaceAll("+", "%20");
}
function Gm(e, t) {
	return typeof e == "string" && e.length > 0 && [...e].length <= t && e.trim() === e && !/\p{Cc}/u.test(e);
}
function Km(e) {
	let t = Nm(e);
	if (!t || !Pm(t, [
		"id",
		"target_type",
		"target_id",
		"sharer_display_name",
		"status",
		"expires_at",
		"revoked_at",
		"max_downloads",
		"consumed_downloads",
		"remaining_downloads",
		"page_views",
		"created_at"
	]) || !Fm(t.id) || t.target_type !== "resource" && t.target_type !== "folder" || !Fm(t.target_id) || !Gm(t.sharer_display_name, 191) || t.status !== "active" && t.status !== "expired" && t.status !== "revoked" || !Lm(t.expires_at) || !Lm(t.created_at) || Date.parse(t.created_at) >= Date.parse(t.expires_at) || !(t.revoked_at === null || Lm(t.revoked_at)) || t.status === "revoked" != (t.revoked_at !== null) || !(t.max_downloads === null || Fm(t.max_downloads)) || !Im(t.consumed_downloads) || !(t.remaining_downloads === null || Im(t.remaining_downloads)) || t.max_downloads === null != (t.remaining_downloads === null) || !Im(t.page_views)) return null;
	let n = Date.parse(t.expires_at) <= Date.now();
	return t.status === "active" && n || t.status === "expired" && !n || t.max_downloads !== null && (Number(t.consumed_downloads) > Number(t.max_downloads) || Number(t.remaining_downloads) > Number(t.max_downloads) - Number(t.consumed_downloads) || (t.status === "expired" || t.status === "revoked") && t.remaining_downloads !== 0) ? null : t;
}
function qm(e, t = null) {
	let n = Nm(e);
	if (t !== null && !Fm(t) || !n || !Pm(n, [
		"shares",
		"has_more",
		"next_before_id"
	]) || !Array.isArray(n.shares) || typeof n.has_more != "boolean" || !(n.next_before_id === null || Fm(n.next_before_id)) || n.has_more !== (n.next_before_id !== null)) throw Error("invalid share management response");
	let r = n.shares.map(Km);
	if (r.some((e) => e === null) || r.some((e, n) => t !== null && Number(e?.id) >= t || n > 0 && Number(r[n - 1]?.id) <= Number(e?.id)) || n.has_more && (r.length === 0 || n.next_before_id !== r.at(-1)?.id)) throw Error("invalid share management response");
	return {
		shares: r,
		has_more: n.has_more,
		next_before_id: n.next_before_id
	};
}
function Jm(e, t, n = location.origin) {
	let r = Nm(e), i = Km(r?.share);
	if (!Fm(t.target_id) || t.target_type !== "resource" && t.target_type !== "folder" || !r || !Pm(r, [
		"share",
		"detail_url",
		"download_url"
	]) || !i || i.target_type !== t.target_type || i.target_id !== t.target_id || i.status !== "active" || i.created_at >= i.expires_at || Date.parse(i.expires_at) !== Date.parse(t.expires_at) || i.max_downloads !== t.max_downloads || i.consumed_downloads !== 0 || i.page_views !== 0 || i.remaining_downloads !== t.max_downloads || typeof r.detail_url != "string") throw Error("invalid share creation response");
	let a = RegExp(`^${n.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}/s/(gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048])$`).exec(r.detail_url)?.[1];
	if (!a || t.target_type === "resource" && !zm(r.download_url, a, "/download", n) || t.target_type === "folder" && r.download_url !== null) throw Error("invalid share creation response");
	return r;
}
function Ym(e, t) {
	let n = Nm(e);
	if (!Fm(t) || !n || !Pm(n, ["revoked_share_id"]) || n.revoked_share_id !== t) throw Error("invalid share revocation response");
	return t;
}
function Xm(e) {
	let t = Nm(e), n = [
		"can_login",
		"can_upload_web",
		"can_upload_api",
		"can_publish_public",
		"can_create_private_share",
		"can_share_folder",
		"can_create_api_token"
	];
	return t && Pm(t, n) && n.every((e) => typeof t[e] == "boolean") ? t : null;
}
function Zm(e) {
	let t = Nm(e), n = [
		"storage_quota_bytes",
		"max_file_size_bytes",
		"max_file_count",
		"monthly_egress_bytes",
		"download_bandwidth_bps",
		"max_share_lifetime_seconds",
		"max_share_downloads"
	];
	return t && Pm(t, n) && n.every((e) => Im(t[e])) ? t : null;
}
function Qm(e) {
	let t = Nm(e), n = Nm(t?.policy), r = Nm(n?.group), i = Xm(n?.capabilities), a = Zm(n?.numeric_limits), o = Zm(n?.system_hard_limits);
	if (!t || !Pm(t, ["policy"]) || !n || !Pm(n, [
		"user_id",
		"group",
		"override_policy_version",
		"capabilities",
		"numeric_limits",
		"system_hard_limits"
	]) || !Fm(n.user_id) || !Fm(n.override_policy_version) || !r || !Pm(r, [
		"id",
		"name",
		"system_key",
		"status",
		"policy_version"
	]) || !Fm(r.id) || typeof r.name != "string" || r.system_key !== null && r.system_key !== "default_admin" && r.system_key !== "default_user" || r.status !== "active" && r.status !== "disabled" || !Fm(r.policy_version) || !i || !a || !o || !Fm(a.max_share_lifetime_seconds) || o.max_share_lifetime_seconds !== 31536e3 || o.max_share_downloads !== 0 || a.max_share_lifetime_seconds > o.max_share_lifetime_seconds) throw Error("invalid Share policy response");
	return {
		can_create_private_share: i.can_create_private_share,
		can_share_folder: i.can_share_folder,
		max_share_lifetime_seconds: a.max_share_lifetime_seconds,
		max_share_downloads: a.max_share_downloads
	};
}
// src/ShareDetail.vue?vue&type=script&setup=true&lang.ts
var $m = { class: "share-page" }, eh = { class: "share-header" }, th = {
	class: "share-content",
	"aria-labelledby": "share-title"
}, nh = { class: "sequence" }, rh = {
	key: 0,
	id: "share-title",
	role: "status"
}, ih = {
	id: "share-title",
	role: "alert"
}, ah = { class: "share-intro" }, oh = { id: "share-title" }, sh = { key: 0 }, ch = ["src"], lh = {
	key: 0,
	role: "alert"
}, uh = {
	key: 1,
	class: "share-actions"
}, dh = ["href", "aria-label"], fh = ["aria-label"], ph = { class: "share-info" }, mh = { class: "share-facts" }, hh = { key: 0 }, gh = ["aria-label"], _h = ["disabled"], vh = {
	key: 1,
	class: "status-line",
	role: "status"
}, yh = {
	key: 2,
	class: "share-empty"
}, bh = {
	key: 3,
	class: "share-entries"
}, xh = ["disabled", "onClick"], Sh = ["src"], Ch = { class: "share-file-actions" }, wh = ["href", "aria-label"], Th = ["aria-label", "onClick"], Eh = {
	class: "status-line error",
	role: "alert"
}, Dh = ["disabled"], Oh = /* @__PURE__ */ Kn({
	__name: "ShareDetail",
	setup(e) {
		let t = Bm(location.pathname) ?? "", n = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), r = /* @__PURE__ */ G(null), i = /* @__PURE__ */ G(null), a = /* @__PURE__ */ G(!1), o = /* @__PURE__ */ G(!1), s = /* @__PURE__ */ G(!1), c = /* @__PURE__ */ G(null), l = /* @__PURE__ */ G(""), u = null, d = $(() => n.value === "en" ? {
			private: "Private share",
			eyebrow: "Restricted access",
			loading: "Loading share...",
			unavailable: "This share is not available.",
			readFailed: "Could not load the share.",
			folderFailed: "Could not load folder contents.",
			retry: "Retry",
			sharedBy: "Shared by",
			created: "Created",
			expires: "Expires",
			size: "Size",
			views: "Page views",
			downloads: "Downloads",
			maximum: "Maximum downloads",
			type: "Type",
			plainText: "Plain text",
			image: "Image",
			remaining: "Downloads remaining",
			unlimited: "Unlimited",
			download: "Download file",
			copy: "Copy direct link",
			copied: "Link copied",
			parent: "Back to parent folder",
			folder: "Folder",
			file: "File",
			empty: "This folder is empty.",
			more: "Load more",
			browse: "Shared contents"
		} : {
			private: "私密分享",
			eyebrow: "受限访问",
			loading: "正在读取分享...",
			unavailable: "此分享当前不可用。",
			readFailed: "暂时无法读取分享。",
			folderFailed: "暂时无法读取文件夹内容。",
			retry: "重试",
			sharedBy: "分享者",
			created: "创建时间",
			expires: "过期时间",
			size: "大小",
			views: "页面访问",
			downloads: "下载次数",
			maximum: "最大下载次数",
			type: "类型",
			plainText: "纯文本",
			image: "图片",
			remaining: "剩余下载",
			unlimited: "不限次数",
			download: "下载文件",
			copy: "复制直链",
			copied: "链接已复制",
			parent: "返回上级目录",
			folder: "文件夹",
			file: "文件",
			empty: "此文件夹为空。",
			more: "加载更多",
			browse: "分享内容"
		}), f = $(() => (i.value?.folders.length ?? 0) + (i.value?.files.length ?? 0));
		function p(e) {
			n.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function m(e) {
			return new Intl.DateTimeFormat(n.value, {
				dateStyle: "medium",
				timeStyle: "short"
			}).format(new Date(e));
		}
		async function h(e, n = !1) {
			if (!o.value && r.value) {
				o.value = !0, c.value = null;
				try {
					let a = n ? i.value?.next_cursor ?? null : null, o = await fetch(`/s/${t}/entries?${Wm(e, a)}`, {
						credentials: "omit",
						headers: { Accept: "application/json" }
					});
					if (o.status === 404 || o.status === 410) {
						i.value = null, r.value = null, s.value = !0;
						return;
					}
					if (!o.ok) throw Error("entries request failed");
					let c = Um(await o.json(), t);
					if (c.current_folder.folder_id !== (e ?? r.value.target_id)) throw Error("wrong folder");
					u = e, i.value = n && i.value ? {
						...c,
						folders: i.value.folders.concat(c.folders),
						files: i.value.files.concat(c.files)
					} : c;
				} catch {
					c.value = {
						id: e,
						append: n
					};
				} finally {
					o.value = !1;
				}
			}
		}
		async function g(e) {
			l.value = await ws(e) ? e : "failed", window.setTimeout(() => {
				l.value === e && (l.value = "");
			}, 1400);
		}
		async function _() {
			if (!a.value) {
				a.value = !0, s.value = !1;
				try {
					let e = await fetch(`/s/${t}/metadata`, {
						credentials: "omit",
						headers: { Accept: "application/json" }
					});
					if (e.status === 404 || e.status === 410) {
						s.value = !0;
						return;
					}
					if (!e.ok) throw Error("metadata request failed");
					r.value = Vm(await e.json(), t), r.value.target_type === "folder" && await h(null);
				} catch {
					r.value = null;
				} finally {
					a.value = !1;
				}
			}
		}
		function v(e) {
			return e.type === null ? d.value.folder : e.type === "text" ? d.value.plainText : e.thumbnail_url ? d.value.image : d.value.file;
		}
		return nr(() => {
			window.addEventListener("gfs:locale", p), _();
		}), rr(() => window.removeEventListener("gfs:locale", p)), (e, t) => (Y(), X("main", $m, [Z("header", eh, [t[4] ||= Z("a", {
			class: "share-wordmark",
			href: "/",
			"aria-label": "GFS"
		}, "GFS", -1), Z("span", null, z(d.value.private), 1)]), Z("section", th, [Z("p", nh, z(d.value.eyebrow), 1), a.value ? (Y(), X("h1", rh, z(d.value.loading), 1)) : r.value ? (Y(), X(J, { key: 2 }, [
			Z("div", ah, [Z("div", null, [
				Z("h1", oh, z(r.value.name || d.value.browse), 1),
				Z("p", null, [Si(z(d.value.sharedBy) + " ", 1), Z("strong", null, z(r.value.sharer_display_name), 1)]),
				r.value.size_bytes === null ? Q("", !0) : (Y(), X("p", sh, z(zt(Yo)(r.value.size_bytes, n.value)) + " · " + z(v(r.value)), 1)),
				Z("p", null, z(d.value.expires) + "：" + z(m(r.value.expires_at)) + " · " + z(d.value.remaining) + "：" + z(r.value.remaining_downloads ?? d.value.unlimited), 1)
			]), r.value.thumbnail_url ? (Y(), X("img", {
				key: 0,
				class: "share-preview",
				src: r.value.thumbnail_url,
				alt: ""
			}, null, 8, ch)) : Q("", !0)]),
			l.value === "failed" ? (Y(), X("p", lh, z(n.value === "en" ? "Copy failed. Copy the download link manually." : "复制失败，请手动复制下载链接。"), 1)) : Q("", !0),
			r.value.download_url ? (Y(), X("div", uh, [Z("a", {
				class: "button button-primary",
				href: r.value.download_url,
				"aria-label": `${d.value.download}: ${r.value.name}`
			}, z(d.value.download), 9, dh), Z("button", {
				class: "button button-secondary",
				type: "button",
				"aria-label": `${d.value.copy}: ${r.value.name}`,
				onClick: t[0] ||= (e) => g(r.value.download_url)
			}, z(l.value === r.value.download_url ? d.value.copied : d.value.copy), 9, fh)])) : Q("", !0),
			Z("details", ph, [Z("summary", null, z(n.value === "en" ? "Share details" : "分享详情"), 1), Z("dl", mh, [
				Z("div", null, [Z("dt", null, z(d.value.created), 1), Z("dd", null, z(m(r.value.created_at)), 1)]),
				Z("div", null, [Z("dt", null, z(d.value.expires), 1), Z("dd", null, z(m(r.value.expires_at)), 1)]),
				Z("div", null, [Z("dt", null, z(d.value.type), 1), Z("dd", null, z(v(r.value)), 1)]),
				r.value.size_bytes === null ? Q("", !0) : (Y(), X("div", hh, [Z("dt", null, z(d.value.size), 1), Z("dd", null, z(zt(Yo)(r.value.size_bytes, n.value)), 1)])),
				Z("div", null, [Z("dt", null, z(d.value.views), 1), Z("dd", null, z(r.value.page_views), 1)]),
				Z("div", null, [Z("dt", null, z(d.value.downloads), 1), Z("dd", null, z(r.value.consumed_downloads), 1)]),
				Z("div", null, [Z("dt", null, z(d.value.maximum), 1), Z("dd", null, z(r.value.max_downloads ?? d.value.unlimited), 1)]),
				Z("div", null, [Z("dt", null, z(d.value.remaining), 1), Z("dd", null, z(r.value.remaining_downloads === null ? d.value.unlimited : r.value.remaining_downloads), 1)])
			])]),
			r.value.target_type === "folder" ? (Y(), X("section", {
				key: 2,
				class: "share-browser",
				"aria-label": d.value.browse
			}, [
				i.value?.parent_folder ? (Y(), X("button", {
					key: 0,
					class: "button button-quiet share-parent",
					type: "button",
					disabled: o.value,
					onClick: t[1] ||= (e) => h(i.value.parent_folder.folder_id)
				}, z(d.value.parent), 9, _h)) : Q("", !0),
				o.value && !i.value ? (Y(), X("p", vh, z(d.value.loading), 1)) : i.value && f.value === 0 ? (Y(), X("p", yh, z(d.value.empty), 1)) : i.value ? (Y(), X("ul", bh, [(Y(!0), X(J, null, q(i.value.folders, (e) => (Y(), X("li", { key: `folder-${e.folder_id}` }, [Z("button", {
					class: "share-folder",
					type: "button",
					disabled: o.value,
					onClick: (t) => h(e.folder_id)
				}, [
					Z("span", null, z(d.value.folder), 1),
					Z("strong", null, z(e.name), 1),
					t[5] ||= Z("span", { "aria-hidden": "true" }, "→", -1)
				], 8, xh)]))), 128)), (Y(!0), X(J, null, q(i.value.files, (e) => (Y(), X("li", {
					key: `file-${e.resource_id}`,
					class: le(["share-file", { "without-thumbnail": !e.thumbnail_url }])
				}, [
					e.thumbnail_url ? (Y(), X("img", {
						key: 0,
						src: e.thumbnail_url,
						alt: ""
					}, null, 8, Sh)) : Q("", !0),
					Z("div", null, [
						Z("span", null, z(v(e)), 1),
						Z("strong", null, z(e.name), 1),
						Z("small", null, z(zt(Yo)(e.size_bytes, n.value)), 1)
					]),
					Z("div", Ch, [Z("a", {
						class: "button button-primary",
						href: e.download_url,
						"aria-label": `${d.value.download}: ${e.name}`
					}, z(d.value.download), 9, wh), Z("button", {
						class: "button button-secondary",
						type: "button",
						"aria-label": `${d.value.copy}: ${e.name}`,
						onClick: (t) => g(e.download_url)
					}, z(l.value === e.download_url ? d.value.copied : d.value.copy), 9, Th)])
				], 2))), 128))])) : Q("", !0),
				c.value ? (Y(), X(J, { key: 4 }, [Z("p", Eh, z(d.value.folderFailed), 1), Z("button", {
					type: "button",
					class: "button button-secondary share-retry",
					onClick: t[2] ||= (e) => c.value && h(c.value.id, c.value.append)
				}, z(d.value.retry), 1)], 64)) : Q("", !0),
				i.value?.next_cursor && !c.value?.append ? (Y(), X("button", {
					key: 5,
					class: "button button-secondary share-more",
					type: "button",
					disabled: o.value,
					onClick: t[3] ||= (e) => h(zt(u), !0)
				}, z(d.value.more), 9, Dh)) : Q("", !0)
			], 8, gh)) : Q("", !0)
		], 64)) : (Y(), X(J, { key: 1 }, [Z("h1", ih, z(s.value ? d.value.unavailable : d.value.readFailed), 1), Z("button", {
			type: "button",
			class: "button button-secondary share-retry",
			onClick: _
		}, z(d.value.retry), 1)], 64))])]));
	}
}), kh = { class: "share-manager-header" }, Ah = { class: "sequence" }, jh = { id: "share-manager-title" }, Mh = {
	key: 0,
	class: "share-manager-target"
}, Nh = { class: "share-manager-header-actions" }, Ph = ["aria-label"], Fh = ["aria-pressed"], Ih = ["aria-pressed"], Lh = ["aria-label", "disabled"], Rh = {
	key: 0,
	class: "share-manager-create",
	"aria-labelledby": "share-create-title"
}, zh = { id: "share-create-title" }, Bh = {
	key: 0,
	class: "status-line error",
	role: "status"
}, Vh = {
	key: 1,
	class: "status-line error",
	role: "status"
}, Hh = ["max"], Uh = ["disabled"], Wh = ["role"], Gh = { class: "one-time-label" }, Kh = {
	key: 0,
	role: "alert"
}, qh = { key: 1 }, Jh = {
	class: "share-manager-index",
	"aria-labelledby": "share-index-title"
}, Yh = { class: "share-manager-index-heading" }, Xh = { id: "share-index-title" }, Zh = ["disabled"], Qh = ["role"], $h = {
	key: 1,
	class: "status-line",
	role: "status"
}, eg = {
	key: 2,
	class: "share-manager-empty"
}, tg = {
	key: 3,
	class: "share-manager-list",
	"aria-live": "polite"
}, ng = { class: "share-manager-identity" }, rg = ["data-state"], ig = ["disabled", "onClick"], ag = ["disabled"], og = /* @__PURE__ */ Kn({
	__name: "SharePanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(null), i = /* @__PURE__ */ G(null), a = /* @__PURE__ */ G(null), o = /* @__PURE__ */ G([]), s = $(() => {
			let e = i.value;
			return e ? o.value.filter((t) => t.target_type === e.targetType && t.target_id === e.targetID) : o.value;
		}), c = /* @__PURE__ */ G(!1), l = /* @__PURE__ */ G(!1), u = /* @__PURE__ */ G(!1), d = /* @__PURE__ */ G(!1), f = /* @__PURE__ */ G(null), p = /* @__PURE__ */ G(""), m = /* @__PURE__ */ G(""), h = /* @__PURE__ */ G(null), g = /* @__PURE__ */ G(""), _ = /* @__PURE__ */ G(null), v = /* @__PURE__ */ G([]), y = /* @__PURE__ */ G(!1), b = /* @__PURE__ */ G(""), x = /* @__PURE__ */ G(""), S = /* @__PURE__ */ G(null), C = 0, w = $(() => t.value === "en" ? {
			sequence: "SHARE CONTROL",
			title: "Private shares",
			close: "Close share controls",
			resource: "Resource",
			folder: "Folder",
			root: "Root",
			targetID: "Target {id}",
			createTitle: "Issue a new link",
			expiry: "Expiry",
			downloads: "Maximum downloads",
			unlimited: "Leave blank for unlimited access.",
			limited: "Current policy requires 1 to {max} downloads.",
			create: "Create share",
			creating: "Creating...",
			denied: "Your current policy does not allow new private shares.",
			folderDenied: "Your current policy does not allow Folder shares.",
			expiryInvalid: "Choose a future expiry within the current policy limit.",
			downloadsInvalid: "Enter a positive download limit allowed by current policy.",
			once: "COPY NOW / SHOWN ONLY THIS TIME",
			detail: "Detail URL",
			direct: "Direct download URL",
			copy: "Copy",
			copied: "Copied",
			dismiss: "Hide URLs",
			issued: "All issued shares",
			refresh: "Refresh",
			loading: "Loading shares...",
			unavailable: "Share data is unavailable.",
			empty: "No shares have been issued.",
			more: "Load older shares",
			share: "Share #{id}",
			active: "Active",
			expired: "Expired",
			revoked: "Revoked",
			created: "Created",
			expires: "Expires",
			views: "Views",
			used: "Downloads",
			remaining: "Remaining",
			unlimitedValue: "Unlimited",
			revoke: "Revoke",
			confirm: "Confirm revoke",
			revoking: "Revoking...",
			createdOK: "Share created. Copy its URLs before closing this panel.",
			revokedOK: "Share revoked.",
			uncertainCreate: "The creation result is uncertain and its one-time URL cannot be recovered. Do not retry in this panel.",
			uncertainRevoke: "The revocation result could not be confirmed. Do not retry it automatically.",
			failed: "The Share request could not be completed."
		} : {
			sequence: "分享控制",
			title: "私密分享",
			close: "关闭分享控制",
			resource: "资源",
			folder: "文件夹",
			root: "根目录",
			targetID: "目标 {id}",
			createTitle: "创建新链接",
			expiry: "有效期",
			downloads: "最大下载次数",
			unlimited: "留空表示不限次数。",
			limited: "当前策略要求填写 1 至 {max} 次。",
			create: "创建分享",
			creating: "正在创建...",
			denied: "当前策略不允许创建新的私密分享。",
			folderDenied: "当前策略不允许分享文件夹。",
			expiryInvalid: "请选择当前策略期限内的未来到期时间。",
			downloadsInvalid: "请输入当前策略允许的正整数下载次数。",
			once: "请立即复制 / 仅显示一次",
			detail: "详情地址",
			direct: "直接下载地址",
			copy: "复制",
			copied: "已复制",
			dismiss: "隐藏地址",
			issued: "全部已创建分享",
			refresh: "刷新",
			loading: "正在读取分享...",
			unavailable: "暂时无法读取分享。",
			empty: "尚未创建分享。",
			more: "加载更早的分享",
			share: "分享 #{id}",
			active: "有效",
			expired: "已到期",
			revoked: "已撤销",
			created: "创建于",
			expires: "到期于",
			views: "浏览",
			used: "已下载",
			remaining: "剩余",
			unlimitedValue: "不限",
			revoke: "撤销",
			confirm: "确认撤销",
			revoking: "正在撤销...",
			createdOK: "分享已创建。关闭此面板前请复制地址。",
			revokedOK: "分享已撤销。",
			uncertainCreate: "无法确认创建结果，且一次性地址无法恢复。请勿在当前面板重试。",
			uncertainRevoke: "无法确认撤销结果，请勿自动重试。",
			failed: "无法完成分享请求。"
		});
		function T(e, t) {
			let n = e;
			for (let [e, r] of Object.entries(t)) n = n.replaceAll(`{${e}}`, String(r));
			return n;
		}
		function E(e) {
			return (/* @__PURE__ */ new Date(e.getTime() - e.getTimezoneOffset() * 6e4)).toISOString().slice(0, 19);
		}
		function ee() {
			let e = a.value?.max_share_lifetime_seconds ?? 604800, t = Math.min(604800, Math.max(1, e - Math.min(5, Math.floor(e / 2))));
			p.value = E(new Date(Date.now() + t * 1e3)), m.value = a.value?.max_share_downloads ? String(a.value.max_share_downloads) : "";
		}
		function D() {
			h.value = null, g.value = "";
		}
		function O(e, t = "") {
			b.value = e, x.value = t;
		}
		function k(e) {
			return typeof e == "object" && e && "status" in e && Number.isInteger(e.status) ? Number(e.status) : 0;
		}
		function te(e) {
			return typeof e == "object" && e && "code" in e && typeof e.code == "string" ? e.code : "";
		}
		function A(e) {
			return te(e) !== "resource_mutation_busy" && ([
				0,
				500,
				502,
				503,
				504
			].includes(k(e)) || te(e) === "response_contract_mismatch");
		}
		async function j(e) {
			l.value = !0;
			try {
				let t = Qm(await window.gfsShareAPI.policy());
				if (!n.value || e !== C || !i.value) return;
				a.value = t, ee();
			} catch {
				n.value && e === C && O("error", w.value.failed);
			} finally {
				e === C && (l.value = !1);
			}
		}
		async function ne(e = !1) {
			if (!n.value || c.value) return !1;
			let t = C, r = e ? f.value : null;
			c.value = !0, e || O("", "");
			try {
				let i = qm(await window.gfsShareAPI.list(r), r);
				if (!n.value || t !== C) return !1;
				if (e) {
					let e = new Set(o.value.map((e) => e.id));
					if (i.shares.some((t) => e.has(t.id))) throw Error("duplicate Share page");
					o.value = [...o.value, ...i.shares];
				} else o.value = i.shares;
				return d.value = i.has_more, f.value = i.next_before_id, !0;
			} catch {
				return n.value && t === C && O("error", w.value.unavailable), !1;
			} finally {
				t === C && (c.value = !1);
			}
		}
		function M() {
			if (!i.value || !a.value) return null;
			let e = new Date(p.value), t = Date.now();
			if (!p.value || Number.isNaN(e.getTime()) || e.getTime() <= t || e.getTime() > t + a.value.max_share_lifetime_seconds * 1e3) return O("error", w.value.expiryInvalid), null;
			let n = a.value.max_share_downloads, r = m.value === "" ? null : Number(m.value);
			return r === null && n === 0 || Number.isSafeInteger(r) && Number(r) > 0 && (n === 0 || Number(r) <= n) ? {
				target_type: i.value.targetType,
				target_id: i.value.targetID,
				expires_at: e.toISOString(),
				max_downloads: r
			} : (O("error", w.value.downloadsInvalid), null);
		}
		async function re() {
			if (u.value || c.value || l.value || y.value || !a.value?.can_create_private_share || i.value?.targetType === "folder" && !a.value.can_share_folder) return;
			let e = M();
			if (!e) return;
			let t = C;
			u.value = !0, D(), O("", "");
			try {
				let r = Jm(await window.gfsShareAPI.create(e), e);
				if (!n.value || t !== C || i.value?.targetID !== e.target_id || i.value.targetType !== e.target_type) return;
				h.value = r, o.value = [r.share, ...o.value.filter((e) => e.id !== r.share.id)], ee(), O("success", w.value.createdOK), await cn(), S.value?.focus();
			} catch (e) {
				if (!n.value || t !== C) return;
				A(e) ? (y.value = !0, O("uncertain", w.value.uncertainCreate)) : O("error", w.value.failed);
			} finally {
				t === C && (u.value = !1);
			}
		}
		async function N(e, t) {
			let r = null;
			for (; n.value && t === C;) {
				let t = qm(await window.gfsShareAPI.list(r), r), n = t.shares.find((t) => t.id === e);
				if (n) return n;
				if (!t.has_more || t.shares.at(-1).id < e) return null;
				r = t.next_before_id;
			}
			return null;
		}
		async function ie(e, t) {
			if (!n.value || t !== C) return;
			_.value = null, h.value?.share.id === e && D();
			let r = await ne(!1);
			n.value && t === C && (r ? O("success", w.value.revokedOK) : (o.value = o.value.filter((t) => t.id !== e), O("error", `${w.value.revokedOK} ${w.value.unavailable}`)));
		}
		async function ae(e) {
			if (e.status === "revoked" || u.value || c.value || v.value.includes(e.id)) return;
			if (_.value !== e.id) {
				_.value = e.id;
				return;
			}
			let t = C;
			u.value = !0, O("", "");
			try {
				Ym(await window.gfsShareAPI.revoke(e.id), e.id), await ie(e.id, t);
			} catch (r) {
				if (!n.value || t !== C) return;
				if (A(r)) {
					try {
						if ((await N(e.id, t))?.status === "revoked") {
							await ie(e.id, t);
							return;
						}
					} catch {}
					if (!n.value || t !== C) return;
					v.value = [.../* @__PURE__ */ new Set([...v.value, e.id])], O("uncertain", w.value.uncertainRevoke);
				} else O("error", w.value.failed);
			} finally {
				t === C && (u.value = !1);
			}
		}
		async function oe(e, t) {
			let n = h.value;
			if (!n || !r.value?.open) return;
			let i = await ws(e, r.value);
			h.value === n && (g.value = i ? t : "failed");
		}
		function se(e) {
			return e === "active" ? w.value.active : e === "expired" ? w.value.expired : w.value.revoked;
		}
		function ce(e) {
			return new Date(e).toLocaleString(t.value);
		}
		function P(e) {
			return `${e.target_type === "resource" ? w.value.resource : w.value.folder} #${e.target_id}`;
		}
		function ue(e = !1) {
			C++, c.value = !1, l.value = !1, u.value = !1, i.value = null, a.value = null, o.value = [], d.value = !1, f.value = null, _.value = null, v.value = [], y.value = !1, D(), O("", ""), e && r.value?.open && r.value.close();
		}
		function de() {
			u.value || (r.value?.close(), ue());
		}
		function F() {
			!r.value?.open && i.value && ue();
		}
		function I(e) {
			n.value = !!e.detail?.authenticated, ue(!0);
		}
		function fe(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function pe(e) {
			window.dispatchEvent(new CustomEvent("gfs:locale-request", { detail: { locale: e } }));
		}
		function L() {
			ue(!0);
		}
		En(go, (e) => {
			_.value = null, e === "shares" && n.value && !u.value && (ue(!0), ne());
		});
		function R(e) {
			if (u.value) return;
			let t = e.detail;
			if (!n.value || !t || t.targetType !== "resource" && t.targetType !== "folder" || !Number.isSafeInteger(t.targetID) || t.targetID <= 0 || !(t.name === null || typeof t.name == "string" && t.name.length > 0)) return;
			ue(), i.value = {
				targetType: t.targetType,
				targetID: t.targetID,
				name: t.name
			}, ee();
			let a = C;
			r.value?.showModal(), j(a), ne(!1);
		}
		return nr(() => {
			window.addEventListener("gfs:session", I), window.addEventListener("gfs:locale", fe), window.addEventListener("gfs:share-open", R), window.addEventListener("pagehide", L), window.addEventListener("pageshow", L), n.value = document.getElementById("app-view")?.hidden === !1;
		}), rr(() => {
			ue(!0), window.removeEventListener("gfs:session", I), window.removeEventListener("gfs:locale", fe), window.removeEventListener("gfs:share-open", R), window.removeEventListener("pagehide", L), window.removeEventListener("pageshow", L);
		}), (e, n) => (Y(), X("dialog", {
			ref_key: "dialog",
			ref: r,
			class: "share-manager-dialog",
			"aria-labelledby": "share-manager-title",
			onClose: F,
			onCancel: n[8] ||= (e) => u.value && e.preventDefault()
		}, [
			Z("header", kh, [Z("div", null, [
				Z("p", Ah, z(w.value.sequence), 1),
				Z("h2", jh, z(w.value.title), 1),
				i.value ? (Y(), X("p", Mh, [Z("strong", null, z(i.value.targetType === "resource" ? w.value.resource : w.value.folder), 1), Si(" " + z(i.value.name ?? w.value.root) + " / " + z(T(w.value.targetID, { id: i.value.targetID })), 1)])) : Q("", !0)
			]), Z("div", Nh, [Z("nav", {
				class: "language-switcher language-switcher-inline",
				"aria-label": t.value === "en" ? "Interface language" : "界面语言"
			}, [Z("button", {
				type: "button",
				"aria-pressed": t.value === "zh-CN",
				onClick: n[0] ||= (e) => pe("zh-CN")
			}, "中文", 8, Fh), Z("button", {
				type: "button",
				"aria-pressed": t.value === "en",
				onClick: n[1] ||= (e) => pe("en")
			}, "EN", 8, Ih)], 8, Ph), Z("button", {
				class: "icon-button",
				type: "button",
				"aria-label": w.value.close,
				disabled: u.value,
				onClick: de
			}, z(w.value.close), 9, Lh)])]),
			i.value ? (Y(), X("section", Rh, [
				Z("h3", zh, z(w.value.createTitle), 1),
				Z("p", null, z(t.value === "en" ? "Anyone with the link can access this item within the limits below." : "持有链接的人可在以下限制内访问此内容。"), 1),
				a.value && !a.value.can_create_private_share ? (Y(), X("p", Bh, z(w.value.denied), 1)) : a.value && i.value?.targetType === "folder" && !a.value.can_share_folder ? (Y(), X("p", Vh, z(w.value.folderDenied), 1)) : Q("", !0),
				Z("form", {
					class: "share-manager-form",
					onSubmit: Za(re, ["prevent"])
				}, [
					Z("label", null, [Z("span", null, z(w.value.expiry), 1), K(Z("input", {
						"onUpdate:modelValue": n[2] ||= (e) => p.value = e,
						name: "share-expiry",
						type: "datetime-local",
						step: "1",
						required: ""
					}, null, 512), [[Va, p.value]])]),
					Z("label", null, [
						Z("span", null, z(w.value.downloads), 1),
						K(Z("input", {
							"onUpdate:modelValue": n[3] ||= (e) => m.value = e,
							name: "share-max-downloads",
							type: "number",
							min: "1",
							max: a.value?.max_share_downloads || void 0,
							step: "1",
							inputmode: "numeric"
						}, null, 8, Hh), [[Va, m.value]]),
						Z("small", null, z(a.value?.max_share_downloads ? T(w.value.limited, { max: a.value.max_share_downloads }) : w.value.unlimited), 1)
					]),
					Z("button", {
						class: "button button-primary",
						type: "submit",
						disabled: u.value || c.value || l.value || y.value || !a.value?.can_create_private_share || i.value?.targetType === "folder" && !a.value.can_share_folder
					}, z(u.value && !_.value ? w.value.creating : w.value.create), 9, Uh)
				], 32),
				x.value ? (Y(), X("p", {
					key: 2,
					class: le(["status-line", { error: b.value === "error" || b.value === "uncertain" }]),
					role: b.value === "error" ? "alert" : "status"
				}, z(x.value), 11, Wh)) : Q("", !0),
				h.value ? (Y(), X("aside", {
					key: 3,
					ref_key: "capabilityPanel",
					ref: S,
					class: "share-manager-capability",
					tabindex: "-1",
					"aria-live": "polite"
				}, [
					Z("p", Gh, z(w.value.once), 1),
					g.value === "failed" ? (Y(), X("p", Kh, z(t.value === "en" ? "Copy failed. Select the URL and copy manually." : "复制失败，请选中地址手动复制。"), 1)) : Q("", !0),
					Z("div", null, [
						Z("strong", null, z(w.value.detail), 1),
						Z("output", null, z(h.value.detail_url), 1),
						Z("button", {
							class: "button button-secondary",
							type: "button",
							onClick: n[4] ||= (e) => oe(h.value.detail_url, "detail")
						}, z(g.value === "detail" ? w.value.copied : w.value.copy), 1)
					]),
					h.value.download_url ? (Y(), X("div", qh, [
						Z("strong", null, z(w.value.direct), 1),
						Z("output", null, z(h.value.download_url), 1),
						Z("button", {
							class: "button button-secondary",
							type: "button",
							onClick: n[5] ||= (e) => oe(h.value.download_url, "download")
						}, z(g.value === "download" ? w.value.copied : w.value.copy), 1)
					])) : Q("", !0),
					Z("button", {
						class: "button button-quiet",
						type: "button",
						onClick: D
					}, z(w.value.dismiss), 1)
				], 512)) : Q("", !0)
			])) : Q("", !0),
			(Y(), pi(zn, {
				to: "#shares-app",
				disabled: !!i.value
			}, [Z("section", Jh, [
				Z("div", Yh, [Z("h3", Xh, z(i.value ? t.value === "en" ? "Links for this item" : "此项目的分享" : w.value.issued), 1), Z("button", {
					class: "button button-quiet",
					type: "button",
					disabled: c.value || u.value,
					onClick: n[6] ||= (e) => ne(!1)
				}, z(w.value.refresh), 9, Zh)]),
				!i.value && x.value ? (Y(), X("p", {
					key: 0,
					class: "status-line",
					role: b.value === "error" ? "alert" : "status"
				}, z(x.value), 9, Qh)) : Q("", !0),
				c.value && !o.value.length ? (Y(), X("p", $h, z(w.value.loading), 1)) : s.value.length ? (Y(), X("ul", tg, [(Y(!0), X(J, null, q(s.value, (e) => (Y(), X("li", {
					key: e.id,
					class: le({ current: i.value })
				}, [
					Z("div", ng, [
						Z("strong", null, z(T(w.value.share, { id: e.id })), 1),
						Z("span", null, z(P(e)), 1),
						Z("span", {
							class: "share-manager-state",
							"data-state": e.status
						}, z(se(e.status)), 9, rg)
					]),
					Z("dl", null, [
						Z("div", null, [Z("dt", null, z(w.value.created), 1), Z("dd", null, z(ce(e.created_at)), 1)]),
						Z("div", null, [Z("dt", null, z(w.value.expires), 1), Z("dd", null, z(ce(e.expires_at)), 1)]),
						Z("div", null, [Z("dt", null, z(w.value.views), 1), Z("dd", null, z(e.page_views), 1)]),
						Z("div", null, [Z("dt", null, z(w.value.used), 1), Z("dd", null, z(e.consumed_downloads), 1)]),
						Z("div", null, [Z("dt", null, z(w.value.remaining), 1), Z("dd", null, z(e.remaining_downloads ?? w.value.unlimitedValue), 1)])
					]),
					e.status === "revoked" ? Q("", !0) : (Y(), X("button", {
						key: 0,
						class: "button button-danger",
						type: "button",
						disabled: u.value || c.value || v.value.includes(e.id),
						onClick: (t) => ae(e)
					}, z(u.value && _.value === e.id ? w.value.revoking : _.value === e.id ? w.value.confirm : w.value.revoke), 9, ig))
				], 2))), 128))])) : (Y(), X("p", eg, z(d.value ? t.value === "en" ? "No matching links on loaded pages." : "已加载的记录中没有匹配项。" : w.value.empty), 1)),
				d.value ? (Y(), X("button", {
					key: 4,
					class: "button button-secondary share-manager-more",
					type: "button",
					disabled: c.value || u.value,
					onClick: n[7] ||= (e) => ne(!0)
				}, z(w.value.more), 9, ag)) : Q("", !0)
			])], 8, ["disabled"]))
		], 544));
	}
}), sg = [
	"upload:file",
	"upload:image",
	"publish:public"
];
function cg(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function lg(e, t) {
	let n = [...t].sort(), r = Object.keys(e).sort();
	return r.length === n.length && r.every((e, t) => e === n[t]);
}
function ug(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function dg(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function fg(e) {
	return typeof e == "string" && e.trim() === e && e.length > 0 && [...e].length <= 255 && !/\p{Cc}/u.test(e);
}
function pg(e) {
	return Array.isArray(e) && e.length > 0 && e.length <= sg.length && e.every((e) => typeof e == "string" && sg.includes(e)) && new Set(e).size === e.length;
}
function mg(e) {
	let t = cg(e);
	if (!t || !lg(t, [
		"id",
		"name",
		"scopes",
		"expires_at",
		"last_used_at",
		"revoked_at",
		"created_at"
	]) || !ug(t.id) || !fg(t.name) || !pg(t.scopes) || !dg(t.expires_at) || !(t.last_used_at === null || dg(t.last_used_at)) || !(t.revoked_at === null || dg(t.revoked_at)) || !dg(t.created_at)) throw Error("invalid token response");
	return t;
}
function hg(e, t = null) {
	let n = cg(e);
	if (!n || !lg(n, [
		"tokens",
		"has_more",
		"next_before_id"
	]) || !Array.isArray(n.tokens) || typeof n.has_more != "boolean" || !(n.next_before_id === null || ug(n.next_before_id)) || n.has_more !== (n.next_before_id !== null)) throw Error("invalid token list response");
	let r = n.tokens.map(mg);
	if (!(t === null || ug(t)) || r.some((e) => t !== null && e.id >= t) || new Set(r.map((e) => e.id)).size !== r.length || r.some((e, t) => t > 0 && e.id >= r[t - 1].id) || n.has_more && (r.length === 0 || n.next_before_id !== r.at(-1)?.id)) throw Error("invalid token list response");
	return {
		tokens: r,
		has_more: n.has_more,
		next_before_id: n.next_before_id
	};
}
function gg(e) {
	let t = cg(e);
	if (!t || !lg(t, ["token", "secret"]) || typeof t.secret != "string" || !/^gfp_v2_[A-Za-z0-9_-]{21}[AQgw]_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(t.secret)) throw Error("invalid token creation response");
	return {
		token: mg(t.token),
		secret: t.secret
	};
}
function _g(e, t) {
	let n = cg(e);
	if (!ug(t) || !n || !lg(n, ["revoked_token_id"]) || n.revoked_token_id !== t) throw Error("invalid token revocation response");
	return t;
}
// src/TokenPanel.vue?vue&type=script&setup=true&lang.ts
var vg = {
	class: "token-panel",
	"aria-labelledby": "token-title"
}, yg = { class: "token-heading" }, bg = { class: "sequence" }, xg = { id: "token-title" }, Sg = ["disabled"], Cg = ["disabled", "aria-expanded"], wg = ["hidden"], Tg = ["placeholder"], Eg = ["value"], Dg = ["disabled"], Og = {
	key: 0,
	class: "status-line error",
	role: "alert"
}, kg = {
	id: "token-secret-title",
	class: "one-time-label"
}, Ag = {
	key: 0,
	role: "alert"
}, jg = { class: "token-actions" }, Mg = {
	key: 2,
	class: "status-line",
	role: "status"
}, Ng = {
	key: 3,
	class: "token-empty"
}, Pg = {
	key: 4,
	class: "token-list",
	"aria-live": "polite"
}, Fg = { class: "token-name" }, Ig = ["data-state"], Lg = {
	key: 0,
	role: "status"
}, Rg = { class: "token-scopes" }, zg = ["disabled", "onClick"], Bg = { id: "revoke-title" }, Vg = ["onClick"], Hg = ["disabled"], Ug = /* @__PURE__ */ Kn({
	__name: "TokenPanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G(!1), o = /* @__PURE__ */ G([]), s = /* @__PURE__ */ G(!1), c = /* @__PURE__ */ G(null), l = /* @__PURE__ */ G(""), u = /* @__PURE__ */ G(""), d = /* @__PURE__ */ G(["upload:file"]), f = /* @__PURE__ */ G(""), p = /* @__PURE__ */ G(!1), m = /* @__PURE__ */ G(), h = 0, g = /* @__PURE__ */ G(null);
		En(go, () => {
			ae(), p.value = !1, y.value = null;
		}, { flush: "sync" });
		let _ = /* @__PURE__ */ G(null), v = /* @__PURE__ */ G(null), y = /* @__PURE__ */ G(null), b = /* @__PURE__ */ G(null), x = /* @__PURE__ */ G(null), S = 0, C = $(() => t.value === "en" ? {
			sequence: "04 / API access",
			title: "Automation tokens",
			description: "Create scoped credentials for curl, PicGo, Typora, and other API clients.",
			refresh: "Refresh",
			loading: "Loading tokens...",
			loadMore: "Load older tokens",
			empty: "No API tokens yet.",
			error: "Token data is unavailable.",
			create: "Create token",
			name: "Token name",
			nameHint: "For example: PicGo on laptop",
			expiry: "Expires",
			scopes: "Permissions",
			creating: "Creating...",
			uploadFile: "Upload files",
			uploadImage: "Upload images",
			publishPublic: "Publish uploaded images",
			scopeRequired: "Select at least one permission.",
			expiryInvalid: "Choose a future expiry within 90 days.",
			secretTitle: "Copy now / shown only this time",
			copy: "Copy token",
			copied: "Copied",
			dismiss: "Hide token",
			active: "Active",
			revoked: "Revoked",
			expired: "Expired",
			neverUsed: "Never used",
			lastUsed: "Last used",
			created: "Created",
			expires: "Expires",
			revoke: "Revoke",
			confirmRevoke: "Confirm revoke",
			revoking: "Revoking...",
			permission: "Your current policy does not allow creating API tokens."
		} : {
			sequence: "04 / API 访问",
			title: "自动化 Token",
			description: "为 curl、PicGo、Typora 和其他 API 客户端创建有限权限凭据。",
			refresh: "刷新",
			loading: "正在读取 Token...",
			loadMore: "加载更早的 Token",
			empty: "尚未创建 API Token。",
			error: "暂时无法读取 Token。",
			create: "创建 Token",
			name: "Token 名称",
			nameHint: "例如：笔记本上的 PicGo",
			expiry: "到期时间",
			scopes: "权限",
			creating: "正在创建...",
			uploadFile: "上传普通文件",
			uploadImage: "上传图片",
			publishPublic: "公开上传的图片",
			scopeRequired: "请至少选择一项权限。",
			expiryInvalid: "请选择未来 90 天内的到期时间。",
			secretTitle: "请立即复制 / 仅显示一次",
			copy: "复制 Token",
			copied: "已复制",
			dismiss: "隐藏 Token",
			active: "有效",
			revoked: "已撤销",
			expired: "已到期",
			neverUsed: "从未使用",
			lastUsed: "上次使用",
			created: "创建于",
			expires: "到期于",
			revoke: "撤销",
			confirmRevoke: "确认撤销",
			revoking: "正在撤销...",
			permission: "当前策略不允许创建 API Token。"
		});
		function w(e) {
			let t = e.getTimezoneOffset() * 6e4;
			return new Date(e.getTime() - t).toISOString().slice(0, 16);
		}
		function T() {
			l.value = "", d.value = ["upload:file"], u.value = w(new Date(Date.now() + 2592e6));
		}
		function E() {
			f.value = "", _.value = null, v.value = null;
		}
		function ee() {
			g.value = null, m.value?.close(), p.value = !1, S++, r.value = !1, D(!1), a.value = !1, b.value = null, o.value = [], s.value = !1, c.value = null, y.value = null, E(), T();
		}
		function D(e) {
			i.value = e, window.dispatchEvent(new CustomEvent("gfs:token-busy", { detail: { busy: e } }));
		}
		function O(e) {
			return typeof e == "object" && e && "code" in e && typeof e.code == "string" ? e.code : "";
		}
		async function k(e = !1) {
			if (!n.value || r.value || i.value) return;
			let t = S;
			r.value = !0, a.value = !1, b.value = null;
			try {
				let r = e ? c.value : null, i = hg(await window.gfsTokenAPI.list(r), r);
				if (!n.value || t !== S) return;
				o.value = e ? [...o.value, ...i.tokens] : i.tokens, s.value = i.has_more, c.value = i.next_before_id;
			} catch {
				n.value && t === S && (a.value = !0);
			} finally {
				t === S && (r.value = !1);
			}
		}
		async function te() {
			if (!n.value || go.value !== "token" || !p.value || i.value || r.value) return;
			let e = h;
			if (d.value.length === 0) {
				a.value = !0, b.value = "scope";
				return;
			}
			let t = new Date(u.value), s = Date.now();
			if (Number.isNaN(t.getTime()) || t.getTime() <= s || t.getTime() > s + 7776e6) {
				a.value = !0, b.value = "expiry";
				return;
			}
			let c = S;
			D(!0), a.value = !1, b.value = null, E();
			try {
				let r = gg(await window.gfsTokenAPI.create({
					name: l.value,
					scopes: d.value,
					expires_at: t.toISOString()
				}));
				if (!n.value || c !== S) return;
				if (o.value = [r.token, ...o.value.filter((e) => e.id !== r.token.id)], p.value = !1, T(), e !== h) {
					g.value = r.token.id;
					return;
				}
				f.value = r.secret, _.value = r.token.id, await cn(), c === S && e === h && x.value?.focus();
			} catch (e) {
				if (!n.value || c !== S) return;
				a.value = !0, O(e) === "permission_denied" && (b.value = "permission");
			} finally {
				c === S && D(!1);
			}
		}
		async function A(e, t = !1) {
			if (e.revoked_at || i.value || r.value) return;
			if (!t) {
				y.value = e.id, m.value?.showModal();
				return;
			}
			if (e.id !== y.value) return;
			m.value?.close();
			let o = S;
			D(!0), a.value = !1, b.value = null;
			let s = !1;
			try {
				if (_g(await window.gfsTokenAPI.revoke(e.id), e.id), !n.value || o !== S) return;
				_.value === e.id && E(), y.value = null, s = !0;
			} catch {
				n.value && o === S && (a.value = !0);
			} finally {
				o === S && D(!1);
			}
			s && n.value && o === S && await k();
		}
		async function j() {
			if (!f.value) return;
			let e = f.value, t = _.value, n = await ws(e);
			f.value === e && _.value === t && (v.value = n);
		}
		function ne(e) {
			return e.revoked_at ? C.value.revoked : Date.parse(e.expires_at) <= Date.now() ? C.value.expired : C.value.active;
		}
		function M(e) {
			return e ? new Date(e).toLocaleString(t.value) : C.value.neverUsed;
		}
		function re(e) {
			return e === "upload:file" ? C.value.uploadFile : e === "upload:image" ? C.value.uploadImage : C.value.publishPublic;
		}
		function N(e) {
			n.value = !!e.detail?.authenticated, ee(), n.value && k();
		}
		function ie(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function ae() {
			h++, E();
		}
		return nr(() => {
			T(), window.addEventListener("gfs:session", N), window.addEventListener("gfs:locale", ie), window.addEventListener("pagehide", ae), window.addEventListener("pageshow", ae), document.getElementById("app-view")?.hidden === !1 && (n.value = !0, k());
		}), rr(() => {
			ee(), window.removeEventListener("gfs:session", N), window.removeEventListener("gfs:locale", ie), window.removeEventListener("pagehide", ae), window.removeEventListener("pageshow", ae);
		}), (e, n) => (Y(), X("section", vg, [
			Z("header", yg, [Z("div", null, [
				Z("p", bg, z(C.value.sequence), 1),
				Z("h2", xg, z(C.value.title), 1),
				Z("p", null, z(C.value.description), 1)
			]), Z("button", {
				class: "button button-quiet",
				type: "button",
				disabled: r.value || i.value,
				onClick: n[0] ||= (e) => k(!1)
			}, z(C.value.refresh), 9, Sg)]),
			Z("button", {
				class: "button button-secondary token-new",
				disabled: i.value,
				"aria-expanded": p.value,
				onClick: n[1] ||= (e) => p.value = !p.value
			}, "＋ " + z(C.value.create), 9, Cg),
			Z("form", {
				class: "token-form",
				hidden: !p.value,
				onSubmit: Za(te, ["prevent"])
			}, [
				Z("label", null, [Z("span", null, z(C.value.name), 1), K(Z("input", {
					"onUpdate:modelValue": n[2] ||= (e) => l.value = e,
					name: "token-name",
					type: "text",
					maxlength: "255",
					placeholder: C.value.nameHint,
					required: ""
				}, null, 8, Tg), [[
					Va,
					l.value,
					void 0,
					{ trim: !0 }
				]])]),
				Z("label", null, [Z("span", null, z(C.value.expiry), 1), K(Z("input", {
					"onUpdate:modelValue": n[3] ||= (e) => u.value = e,
					name: "token-expiry",
					type: "datetime-local",
					required: ""
				}, null, 512), [[Va, u.value]])]),
				Z("fieldset", null, [Z("legend", null, z(C.value.scopes), 1), (Y(!0), X(J, null, q(zt(sg), (e) => (Y(), X("label", {
					key: e,
					class: "token-scope"
				}, [
					K(Z("input", {
						"onUpdate:modelValue": n[4] ||= (e) => d.value = e,
						type: "checkbox",
						value: e
					}, null, 8, Eg), [[Ha, d.value]]),
					Z("span", null, z(re(e)), 1),
					Z("code", null, z(e), 1)
				]))), 128))]),
				Z("button", {
					class: "button button-primary",
					type: "submit",
					disabled: i.value || r.value
				}, z(i.value ? C.value.creating : C.value.create), 9, Dg)
			], 40, wg),
			a.value ? (Y(), X("p", Og, z(b.value === "permission" ? C.value.permission : b.value === "scope" ? C.value.scopeRequired : b.value === "expiry" ? C.value.expiryInvalid : C.value.error), 1)) : Q("", !0),
			f.value ? (Y(), X("aside", {
				key: 1,
				ref_key: "secretPanel",
				ref: x,
				class: "token-secret",
				"aria-labelledby": "token-secret-title",
				role: "status",
				"aria-live": "polite",
				tabindex: "-1"
			}, [Z("div", null, [
				Z("p", kg, z(C.value.secretTitle), 1),
				Z("output", null, z(f.value), 1),
				v.value === !1 ? (Y(), X("p", Ag, z(t.value === "en" ? "Copy failed. Select the token and copy manually." : "复制失败，请选中 Token 手动复制。"), 1)) : Q("", !0)
			]), Z("div", jg, [Z("button", {
				class: "button button-secondary",
				type: "button",
				onClick: j
			}, z(v.value ? C.value.copied : C.value.copy), 1), Z("button", {
				class: "button button-quiet",
				type: "button",
				onClick: E
			}, z(C.value.dismiss), 1)])], 512)) : Q("", !0),
			r.value && o.value.length === 0 ? (Y(), X("p", Mg, z(C.value.loading), 1)) : !r.value && o.value.length === 0 ? (Y(), X("p", Ng, z(C.value.empty), 1)) : (Y(), X("ul", Pg, [(Y(!0), X(J, null, q(o.value, (e) => (Y(), X("li", { key: e.id }, [
				Z("div", Fg, [
					Z("strong", null, z(e.name), 1),
					Z("span", { "data-state": ne(e) }, z(ne(e)), 9, Ig),
					e.id === g.value && !e.revoked_at ? (Y(), X("small", Lg, z(t.value === "en" ? "Created after leaving this page. The secret cannot be shown again. Revoke this token if unused." : "离开页面后已创建，密钥无法再次显示。若未使用，请撤销此 Token。"), 1)) : Q("", !0)
				]),
				Z("div", Rg, [(Y(!0), X(J, null, q(e.scopes, (e) => (Y(), X("code", { key: e }, z(e), 1))), 128))]),
				Z("dl", null, [
					Z("div", null, [Z("dt", null, z(C.value.created), 1), Z("dd", null, z(M(e.created_at)), 1)]),
					Z("div", null, [Z("dt", null, z(C.value.expires), 1), Z("dd", null, z(M(e.expires_at)), 1)]),
					Z("div", null, [Z("dt", null, z(C.value.lastUsed), 1), Z("dd", null, z(M(e.last_used_at)), 1)])
				]),
				e.revoked_at ? Q("", !0) : (Y(), X("button", {
					key: 0,
					class: "button button-quiet",
					type: "button",
					disabled: i.value || r.value,
					onClick: (t) => A(e)
				}, z(i.value && y.value === e.id ? C.value.revoking : y.value === e.id ? C.value.confirmRevoke : C.value.revoke), 9, zg))
			]))), 128))])),
			Z("dialog", {
				ref_key: "confirmation",
				ref: m,
				class: "danger-dialog",
				"aria-labelledby": "revoke-title",
				onClose: n[6] ||= (e) => y.value = null
			}, [Z("h3", Bg, z(C.value.confirmRevoke), 1), (Y(!0), X(J, null, q(o.value, (e) => (Y(), X(J, { key: e.id }, [e.id === y.value ? (Y(), X(J, { key: 0 }, [
				Z("strong", null, z(e.name), 1),
				Z("p", null, z(t.value === "en" ? "Clients using this token will lose access." : "使用此 Token 的客户端将失去访问权限。"), 1),
				Z("button", {
					autofocus: "",
					class: "button button-quiet",
					onClick: n[5] ||= (e) => m.value?.close()
				}, z(t.value === "en" ? "Cancel" : "取消"), 1),
				Z("button", {
					class: "button button-danger",
					onClick: (t) => A(e, !0)
				}, z(C.value.confirmRevoke), 9, Vg)
			], 64)) : Q("", !0)], 64))), 128))], 544),
			s.value ? (Y(), X("button", {
				key: 5,
				class: "button button-secondary token-more",
				type: "button",
				disabled: r.value || i.value,
				onClick: n[7] ||= (e) => k(!0)
			}, z(C.value.loadMore), 9, Hg)) : Q("", !0)
		]));
	}
});
// src/uploads.ts
function Wg(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function Gg(e, t) {
	let n = Object.keys(e).sort(), r = [...t].sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function Kg(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function qg(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function Jg(e, t) {
	return typeof e == "string" && [...e].length <= t && !/\p{Cc}/u.test(e);
}
function Yg(e) {
	return Jg(e, 1024) && new TextEncoder().encode(e).length <= 1024 && e.trim() === e && !/[\\/]/.test(e);
}
function Xg(e) {
	if (typeof e != "string") return !1;
	try {
		let t = new URL(e);
		return (t.protocol === "https:" || t.protocol === "http:") && t.username === "" && t.password === "";
	} catch {
		return !1;
	}
}
function Zg(e, t, n, r = "file") {
	let i = Wg(e), a = i && Wg(i.resource), o = a?.tag_ids;
	if (!i || !Gg(i, ["resource"]) || !a || !Gg(a, [
		"id",
		"folder_id",
		"name",
		"title",
		"description",
		"tag_ids",
		"type",
		"state",
		"size_bytes",
		"created_at",
		"updated_at"
	]) || !Kg(a.id) || !Kg(a.folder_id) || a.name !== t.name || !Yg(a.name) || !Jg(a.title, 255) || !Jg(a.description, 4096) || !Array.isArray(o) || o.length > 100 || o.some((e, t) => !Kg(e) || t > 0 && Number(e) <= Number(o[t - 1])) || a.type !== r || a.state !== "active" || !Number.isSafeInteger(a.size_bytes) || Number(a.size_bytes) < 0 || a.size_bytes !== t.size || !qg(a.created_at) || !qg(a.updated_at) || n !== void 0 && (a.folder_id !== n.folderID || a.title !== n.title || a.description !== n.description || o.length !== n.tagIDs.length || o.some((e, t) => e !== n.tagIDs[t]))) throw Error("invalid upload response");
	return a;
}
function Qg(e, t, n, r) {
	let i = Wg(e);
	if (!i || !Gg(i, [
		"resource",
		"public_id",
		"url"
	]) || (r ? typeof i.public_id != "string" || !/^[A-Za-z0-9_-]{43}$/.test(i.public_id) || !Xg(i.url) : i.public_id !== null || i.url !== null)) throw Error("invalid image upload response");
	return {
		resource: Zg({ resource: i.resource }, t, n),
		public_id: i.public_id,
		url: i.url
	};
}
function $g(e) {
	let t = Wg(e), n = (t && Wg(t.payload))?.resource_id;
	return {
		status: t && Number.isInteger(t.status) ? Number(t.status) : 0,
		code: t && typeof t.code == "string" ? t.code : "",
		resourceID: t?.status === 500 && t.code === "commit_unknown" && Kg(n) ? n : null
	};
}
// src/UploadPanel.vue?vue&type=script&setup=true&lang.ts
var e_ = {
	class: "upload-panel",
	"aria-labelledby": "upload-title"
}, t_ = { class: "panel-heading" }, n_ = { class: "sequence" }, r_ = { id: "upload-title" }, i_ = { class: "upload-work" }, a_ = { class: "resource-views" }, o_ = ["aria-pressed"], s_ = ["aria-pressed"], c_ = ["disabled"], l_ = {
	key: 0,
	value: null
}, u_ = ["value"], d_ = ["hidden"], f_ = ["aria-expanded"], p_ = ["hidden"], m_ = { class: "upload-description" }, h_ = { class: "upload-tags" }, g_ = ["value"], __ = ["hidden"], v_ = { class: "drop-copy" }, y_ = ["aria-label", "disabled"], b_ = ["hidden"], x_ = ["disabled"], S_ = { class: "upload-description" }, C_ = ["disabled"], w_ = ["disabled"], T_ = {
	key: 0,
	class: "upload-queue-heading"
}, E_ = ["disabled"], D_ = {
	key: 1,
	class: "upload-empty"
}, O_ = {
	key: 2,
	class: "upload-list",
	"aria-live": "polite"
}, k_ = ["data-state"], A_ = { class: "upload-file" }, j_ = ["value", "aria-label"], M_ = { class: "upload-result" }, N_ = {
	key: 1,
	class: "upload-error",
	role: "alert"
}, P_ = { class: "upload-actions" }, F_ = ["onClick"], I_ = ["onClick"], L_ = ["onClick"], R_ = {
	key: 2,
	class: "image-link-tools"
}, z_ = ["onClick"], B_ = { key: 0 }, V_ = {
	key: 0,
	role: "alert"
}, H_ = 2, U_ = /* @__PURE__ */ Kn({
	__name: "UploadPanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G([]), a = /* @__PURE__ */ G(null), o = /* @__PURE__ */ G(null), s = /* @__PURE__ */ G([]), c = $(() => Pc(s.value)), l = $(() => s.value.find((e) => e.parent_id === null));
		function u(e) {
			let t = new Map(s.value.map((e) => [e.id, e]));
			for (let n of e) t.set(n.id, n);
			s.value = [...t.values()], o.value = e[e.length - 1].id;
		}
		let d = /* @__PURE__ */ G([]), f = /* @__PURE__ */ G(""), p = /* @__PURE__ */ G(""), m = /* @__PURE__ */ G([]), h = /* @__PURE__ */ G(!1), g = /* @__PURE__ */ G("note.txt"), _ = /* @__PURE__ */ G(""), v = 1, y = 0, b = 0, x = !1, S = !1, C = /* @__PURE__ */ new Map(), w = $(() => t.value === "en" ? {
			sequence: "01 / New resources",
			title: "Upload files",
			description: "Choose, drop, or paste images. Each file uploads independently.",
			choose: "Choose or drop files",
			paste: "You can also paste images from the clipboard.",
			empty: "No files queued.",
			queue: "Upload queue",
			queued: "Queued",
			uploading: "Uploading",
			processing: "Processing",
			succeeded: "Uploaded",
			failed: "Failed",
			unknown: "Outcome unknown",
			checking: "Checking",
			retry: "Retry",
			recheck: "Recheck",
			remove: "Remove",
			clear: "Clear finished",
			progress: "Upload progress for {name}",
			resource: "Resource {id}",
			generic: "The upload could not be completed.",
			invalid: "The server rejected this file.",
			permission: "Your current policy does not allow this upload.",
			quota: "Your storage quota is exhausted.",
			large: "This file exceeds the upload limit.",
			rate: "Too many uploads are active. Retry later.",
			storage: "Host storage is unavailable.",
			unavailable: "The upload service is unavailable.",
			uncertain: "Do not retry. Recheck whether resource {id} was created.",
			uncertainNoID: "Do not retry. Refresh the resource list and reconcile this upload manually.",
			notFound: "The resource was not found yet. Recheck later.",
			target: "Upload destination",
			metadata: "Metadata for newly queued files",
			resourceTitle: "Title",
			resourceDescription: "Description",
			tags: "Tags",
			loadingFolders: "Loading folders...",
			publishImages: "Validate and publish images",
			textName: "Text filename (.txt)",
			textBody: "Plain text",
			createText: "Create text resource",
			copyURL: "Copy URL",
			copyMarkdown: "Copy Markdown",
			copyHTML: "Copy HTML",
			copyBBCode: "Copy BBCode",
			qr: "Image link QR code",
			copied: "Copied",
			copyFailed: "Copy failed"
		} : {
			sequence: "01 / 新建资源",
			title: "上传文件",
			description: "选择、拖放或粘贴图片；每个文件独立上传。",
			choose: "选择或拖放多个文件",
			paste: "也可以直接粘贴剪贴板中的图片。",
			empty: "暂无待上传文件。",
			queue: "上传队列",
			queued: "等待上传",
			uploading: "正在上传",
			processing: "服务端处理中",
			succeeded: "上传完成",
			failed: "上传失败",
			unknown: "结果不确定",
			checking: "正在复查",
			retry: "重试",
			recheck: "复查",
			remove: "移除",
			clear: "清除已完成项",
			progress: "{name} 的上传进度",
			resource: "资源 {id}",
			generic: "上传未能完成。",
			invalid: "服务端拒绝了此文件。",
			permission: "当前策略不允许此上传。",
			quota: "存储配额已用尽。",
			large: "文件超过上传大小限制。",
			rate: "当前上传过多，请稍后重试。",
			storage: "宿主存储空间不足。",
			unavailable: "上传服务暂时不可用。",
			uncertain: "请勿重试。请复查资源 {id} 是否已创建。",
			uncertainNoID: "请勿重试。请刷新资源列表并手动核对此上传。",
			notFound: "尚未找到该资源，请稍后复查。",
			target: "上传目标",
			metadata: "新入队文件的元数据",
			resourceTitle: "标题",
			resourceDescription: "描述",
			tags: "标签",
			loadingFolders: "正在读取文件夹...",
			publishImages: "验证并公开图片",
			textName: "文本文件名（.txt）",
			textBody: "纯文本内容",
			createText: "新建文本资源",
			copyURL: "复制原图 URL",
			copyMarkdown: "复制 Markdown",
			copyHTML: "复制 HTML",
			copyBBCode: "复制 BBCode",
			qr: "原图链接二维码",
			copied: "已复制",
			copyFailed: "复制失败"
		}), T = $(() => i.value.some((e) => e.state === "queued" || e.state === "uploading" || e.state === "processing"));
		Tn(() => {
			vo.value = i.value.filter((e) => e.state !== "succeeded").length;
		});
		let E = /* @__PURE__ */ G("files"), ee = /* @__PURE__ */ G(), D = /* @__PURE__ */ G(!1), O = null;
		function k(e) {
			n.value && go.value === "library" && !document.querySelector("dialog[open]") && O && e.detail === O && (E.value = "files", h.value = !1, o.value = O, D.value = !0, ee.value?.showModal());
		}
		let te = /* @__PURE__ */ G(!1), A = $(() => i.value.some((e) => e.state === "succeeded" || e.state === "failed"));
		function j(e, t) {
			let n = e;
			for (let [e, r] of Object.entries(t)) n = n.replaceAll(`{${e}}`, String(r));
			return n;
		}
		function ne(e) {
			return e < 1024 ? `${e} B` : e < 1048576 ? `${(e / 1024).toFixed(1)} KiB` : e < 1073741824 ? `${(e / 1048576).toFixed(1)} MiB` : `${(e / 1073741824).toFixed(1)} GiB`;
		}
		function M() {
			window.dispatchEvent(new CustomEvent("gfs:upload-busy", { detail: { busy: T.value } }));
		}
		function re(e, t = !1) {
			if (!n.value || o.value === null) return;
			let r = c.value.find((e) => e.id === o.value)?.path;
			if (!r) return;
			let a = {
				folderID: o.value,
				title: f.value,
				description: p.value,
				tagIDs: [...m.value].sort((e, t) => e - t)
			};
			for (let n of e) {
				let e = n.type.startsWith("image/") || /\.(?:jpe?g|png|gif|webp)$/i.test(n.name);
				i.value.push({
					id: v++,
					file: n,
					destination: r,
					state: "queued",
					progress: 0,
					resourceID: null,
					errorCode: "",
					errorStatus: 0,
					metadata: {
						...a,
						tagIDs: [...a.tagIDs]
					},
					image: !t && e,
					text: t,
					imagePublish: !t && h.value && e,
					imageURL: null,
					copyState: ""
				});
			}
			se();
		}
		function N() {
			!T.value && n.value && o.value !== null && (!g.value.endsWith(".txt") || new TextEncoder().encode(_.value).length > 1 << 20 || (re([new File([_.value], g.value, { type: "text/plain" })], !0), _.value = ""));
		}
		function ie(e) {
			let t = e.target;
			t.files && re(t.files), t.value = "";
		}
		function ae(e) {
			r.value = !1, e.dataTransfer?.files && re(e.dataTransfer.files);
		}
		function oe(e) {
			if (!n.value || E.value !== "files" || document.querySelector("dialog[open]:not(.quick-upload)") || go.value !== "upload" && !(go.value === "library" && ee.value?.open) || e.target instanceof Element && e.target.closest("input, textarea, select, [contenteditable]")) return;
			let t = [...e.clipboardData?.items ?? []].filter((e) => e.kind === "file" && e.type.startsWith("image/")).map((e) => e.getAsFile()).filter((e) => e !== null);
			t.length && (e.preventDefault(), re(t));
		}
		function se() {
			if (n.value) {
				for (; y < H_;) {
					let e = i.value.find((e) => e.state === "queued");
					if (!e) break;
					ce(e);
				}
				M(), y === 0 && !i.value.some((e) => e.state === "queued") && x && P();
			}
		}
		async function ce(e) {
			let t = b;
			y++, e.state = "uploading", e.progress = 0, e.resourceID = null, e.errorCode = "", e.errorStatus = 0, M();
			try {
				let r = (n, r, i) => {
					t === b && e.state === "uploading" && (e.progress = i && r > 0 ? Math.min(100, Math.round(n * 100 / r)) : null, e.progress === 100 && (e.state = "processing"));
				}, i = e.image ? window.gfsUploadAPI.uploadImage(e.file, e.metadata, e.imagePublish, r) : window.gfsUploadAPI.upload(e.file, e.metadata, r, e.text ? "text" : void 0);
				C.set(e.id, i.abort);
				let a = await i.promise, o = e.image ? Qg(a, e.file, e.metadata, e.imagePublish) : null, s = o ? o.resource : Zg(a, e.file, e.metadata, e.text ? "text" : "file");
				if (t !== b || !n.value) return;
				e.resourceID = s.id, e.progress = 100, e.state = "succeeded", e.imageURL = o?.url ?? null, x = !0;
			} catch (r) {
				if (t !== b || !n.value) return;
				let i = $g(r);
				e.errorCode = i.code, e.errorStatus = i.status, e.resourceID = i.resourceID, e.state = i.code === "commit_unknown" || i.code === "response_contract_mismatch" || i.status === 0 || i.status >= 500 && i.status !== 507 ? "unknown" : "failed";
			} finally {
				C.delete(e.id), t === b && (y--, se());
			}
		}
		async function P() {
			if (S || !n.value) return;
			let e = b, t = !1;
			S = !0, x = !1;
			try {
				await window.gfsUploadAPI.refreshResources();
			} catch {
				t = !0, x = !0;
			} finally {
				e === b && (S = !1, !t && x && y === 0 && !i.value.some((e) => e.state === "queued") && P());
			}
		}
		function ue(e) {
			e.state === "failed" && (e.state = "queued", e.progress = 0, se());
		}
		async function de(e) {
			if (e.state !== "unknown" || e.resourceID === null) return;
			let t = b;
			e.state = "checking";
			try {
				let r = Zg(await window.gfsUploadAPI.recheck(e.resourceID), e.file, e.metadata, e.text ? "text" : "file");
				if (r.id !== e.resourceID) throw Error("wrong upload target");
				if (t !== b || !n.value) return;
				e.resourceID = r.id, e.progress = 100, e.state = "succeeded", x = !0, se();
			} catch (r) {
				if (t !== b || !n.value) return;
				let i = $g(r);
				e.errorCode = i.status === 404 ? "not_found" : i.code, e.errorStatus = i.status, e.state = "unknown";
			}
		}
		function F(e) {
			e.state !== "uploading" && e.state !== "processing" && e.state !== "queued" && e.state !== "checking" && (i.value = i.value.filter((t) => t.id !== e.id));
		}
		function I() {
			i.value = i.value.filter((e) => e.state !== "succeeded" && e.state !== "failed");
		}
		function fe(e) {
			return e.state === "uploading" ? e.progress === null ? w.value.uploading : `${w.value.uploading} ${e.progress}%` : e.state === "succeeded" && e.resourceID !== null ? `${w.value.succeeded} / ${j(w.value.resource, { id: e.resourceID })}` : w.value[e.state];
		}
		function pe(e) {
			return e.state === "unknown" ? e.errorCode === "not_found" ? w.value.notFound : e.resourceID === null ? w.value.uncertainNoID : j(w.value.uncertain, { id: e.resourceID }) : e.errorCode === "permission_denied" ? w.value.permission : e.errorCode === "quota_exceeded" ? w.value.quota : e.errorCode === "invalid_request" ? e.errorStatus === 413 ? w.value.large : w.value.invalid : e.errorCode === "rate_limited" || e.errorStatus === 429 ? w.value.rate : e.errorCode === "insufficient_storage" || e.errorStatus === 507 ? w.value.storage : e.errorCode === "service_unavailable" || e.errorStatus === 503 ? w.value.unavailable : w.value.generic;
		}
		function L() {
			ee.value?.close(), D.value = !1, O = null, b++;
			for (let e of C.values()) e();
			C.clear(), y = 0, x = !1, S = !1, r.value = !1, i.value = [], o.value = null, s.value = [], d.value = [], f.value = "", p.value = "", m.value = [], h.value = !1, E.value = "files", te.value = !1, g.value = "note.txt", _.value = "", a.value && (a.value.value = ""), M();
		}
		function R(e) {
			n.value = !!e.detail?.authenticated, L();
		}
		function me(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function he(e) {
			let t = e.detail;
			if (!t || !Number.isSafeInteger(t.folderID) || Number(t.folderID) <= 0 || !Array.isArray(t.folders) || !Array.isArray(t.tags)) return;
			let n = new Map(s.value.map((e) => [e.id, e]));
			for (let e of t.folders) n.set(e.id, e);
			s.value = [...n.values()], d.value = t.tags, D.value || O === t.folderID && o.value !== null || (o.value = Number(t.folderID)), O = Number(t.folderID);
			let r = new Set(d.value.map((e) => e.id));
			m.value = m.value.filter((e) => r.has(e));
		}
		function ge(e) {
			e.persisted && (L(), location.reload());
		}
		return nr(() => {
			window.addEventListener("gfs:session", R), window.addEventListener("gfs:locale", me), window.addEventListener("gfs:library-context", he), window.addEventListener("gfs:quick-upload", k), window.addEventListener("pagehide", L), window.addEventListener("pageshow", ge), document.addEventListener("paste", oe), document.getElementById("app-view")?.hidden === !1 && (n.value = !0);
		}), rr(() => {
			L(), window.removeEventListener("gfs:session", R), window.removeEventListener("gfs:locale", me), window.removeEventListener("gfs:library-context", he), window.removeEventListener("gfs:quick-upload", k), window.removeEventListener("pagehide", L), window.removeEventListener("pageshow", ge), document.removeEventListener("paste", oe);
		}), (e, n) => (Y(), X(J, null, [(Y(), pi(zn, { to: "#workspace" }, [Z("dialog", {
			id: "quick-upload",
			ref_key: "quick",
			ref: ee,
			class: "quick-upload",
			"aria-labelledby": "upload-title",
			onClose: n[0] ||= (e) => D.value = !1
		}, null, 544)])), (Y(), pi(zn, {
			to: "#quick-upload",
			disabled: !D.value
		}, [Z("section", e_, [
			n[18] ||= Z("div", {
				class: "panel-index",
				"aria-hidden": "true"
			}, "01", -1),
			Z("div", t_, [
				Z("p", n_, z(w.value.sequence), 1),
				Z("h2", r_, z(E.value === "files" ? w.value.title : w.value.createText), 1),
				D.value ? (Y(), X(J, { key: 0 }, [Z("button", {
					class: "button button-quiet",
					onClick: n[1] ||= (e) => {
						ee.value?.close(), zt(yo)("upload");
					}
				}, z(t.value === "en" ? "Transfers" : "传输中心"), 1), Z("button", {
					class: "button button-quiet",
					onClick: n[2] ||= (e) => ee.value?.close()
				}, z(t.value === "en" ? "Close" : "关闭"), 1)], 64)) : (Y(), X("button", {
					key: 1,
					class: "button button-quiet",
					onClick: n[3] ||= (e) => zt(yo)("library")
				}, "← " + z(t.value === "en" ? "My files" : "我的文件"), 1))
			]),
			Z("div", i_, [
				Z("div", a_, [Z("button", {
					class: "button button-quiet",
					"aria-pressed": E.value === "files",
					onClick: n[4] ||= (e) => E.value = "files"
				}, z(w.value.title), 9, o_), Z("button", {
					class: "button button-quiet",
					"aria-pressed": E.value === "text",
					onClick: n[5] ||= (e) => E.value = "text"
				}, z(w.value.createText), 9, s_)]),
				Z("fieldset", {
					class: "upload-metadata",
					disabled: T.value || o.value === null
				}, [
					Z("legend", null, z(t.value === "en" ? "Apply to new files" : "仅应用于之后添加的文件"), 1),
					Z("label", null, [Z("span", null, z(w.value.target), 1), K(Z("select", { "onUpdate:modelValue": n[6] ||= (e) => o.value = e }, [o.value === null ? (Y(), X("option", l_, z(w.value.loadingFolders), 1)) : Q("", !0), (Y(!0), X(J, null, q(c.value, (e) => (Y(), X("option", {
						key: e.id,
						value: e.id
					}, z(e.path), 9, u_))), 128))], 512), [[
						Wa,
						o.value,
						void 0,
						{ number: !0 }
					]])]),
					Z("label", {
						class: "publish-option",
						hidden: E.value !== "files"
					}, [K(Z("input", {
						"onUpdate:modelValue": n[7] ||= (e) => h.value = e,
						type: "checkbox"
					}, null, 512), [[Ha, h.value]]), Si(" " + z(w.value.publishImages), 1)], 8, d_),
					Z("button", {
						class: "button button-quiet",
						type: "button",
						"aria-expanded": te.value,
						onClick: n[8] ||= (e) => te.value = !te.value
					}, z(te.value ? "−" : "+") + " " + z(w.value.resourceTitle) + " · " + z(w.value.resourceDescription) + " · " + z(w.value.tags), 9, f_),
					l.value ? (Y(), pi(Qd, {
						key: 0,
						root: l.value,
						locale: t.value,
						onChoose: u
					}, null, 8, ["root", "locale"])) : Q("", !0),
					Z("div", {
						class: "upload-extra",
						hidden: !te.value
					}, [
						Z("label", null, [Z("span", null, z(w.value.resourceTitle), 1), K(Z("input", {
							"onUpdate:modelValue": n[9] ||= (e) => f.value = e,
							type: "text",
							maxlength: "255"
						}, null, 512), [[Va, f.value]])]),
						Z("label", m_, [Z("span", null, z(w.value.resourceDescription), 1), K(Z("textarea", {
							"onUpdate:modelValue": n[10] ||= (e) => p.value = e,
							maxlength: "4096",
							rows: "2"
						}, null, 512), [[Va, p.value]])]),
						Z("div", h_, [Z("span", null, z(w.value.tags), 1), (Y(!0), X(J, null, q(d.value, (e) => (Y(), X("label", { key: e.id }, [K(Z("input", {
							"onUpdate:modelValue": n[11] ||= (e) => m.value = e,
							type: "checkbox",
							value: e.id
						}, null, 8, g_), [[Ha, m.value]]), Si(" " + z(e.name), 1)]))), 128))])
					], 8, p_)
				], 8, c_),
				Z("label", {
					hidden: E.value !== "files",
					class: le(["drop-zone", { "drag-active": r.value }]),
					onDragenter: n[12] ||= Za((e) => r.value = !0, ["prevent"]),
					onDragover: n[13] ||= Za((e) => r.value = !0, ["prevent"]),
					onDragleave: n[14] ||= Za((e) => r.value = !1, ["prevent"]),
					onDrop: Za(ae, ["prevent"])
				}, [
					n[17] ||= Z("span", {
						class: "drop-glyph",
						"aria-hidden": "true"
					}, "+", -1),
					Z("span", v_, [Z("strong", null, z(w.value.choose), 1), Z("span", null, z(w.value.paste), 1)]),
					Z("input", {
						ref_key: "input",
						ref: a,
						type: "file",
						multiple: "",
						"aria-label": w.value.choose,
						disabled: o.value === null,
						onChange: ie
					}, null, 40, y_)
				], 42, __),
				Z("form", {
					hidden: E.value !== "text",
					class: "upload-metadata",
					onSubmit: Za(N, ["prevent"])
				}, [
					Z("label", null, [Z("span", null, z(w.value.textName), 1), K(Z("input", {
						"onUpdate:modelValue": n[15] ||= (e) => g.value = e,
						type: "text",
						required: "",
						maxlength: "255",
						pattern: ".*\\.txt",
						disabled: T.value || o.value === null
					}, null, 8, x_), [[Va, g.value]])]),
					Z("label", S_, [Z("span", null, z(w.value.textBody), 1), K(Z("textarea", {
						"onUpdate:modelValue": n[16] ||= (e) => _.value = e,
						rows: "4",
						maxlength: "1048576",
						disabled: T.value || o.value === null
					}, null, 8, C_), [[Va, _.value]])]),
					Z("button", {
						class: "button button-secondary",
						type: "submit",
						disabled: T.value || o.value === null
					}, z(w.value.createText), 9, w_)
				], 40, b_),
				i.value.length ? (Y(), X("header", T_, [Z("strong", null, z(w.value.queue), 1), A.value ? (Y(), X("button", {
					key: 0,
					class: "button button-quiet",
					type: "button",
					disabled: T.value,
					onClick: I
				}, z(w.value.clear), 9, E_)) : Q("", !0)])) : (Y(), X("p", D_, z(w.value.empty), 1)),
				i.value.length ? (Y(), X("ul", O_, [(Y(!0), X(J, null, q(i.value, (e) => (Y(), X("li", {
					key: e.id,
					"data-state": e.state
				}, [
					Z("div", A_, [Z("strong", null, z(e.file.name), 1), Z("span", null, z(ne(e.file.size)) + " · " + z(e.destination), 1)]),
					e.state === "uploading" || e.state === "processing" ? (Y(), X("progress", {
						key: 0,
						max: "100",
						value: e.progress ?? void 0,
						"aria-label": j(w.value.progress, { name: e.file.name })
					}, null, 8, j_)) : Q("", !0),
					Z("p", M_, z(fe(e)), 1),
					e.state === "failed" || e.state === "unknown" ? (Y(), X("p", N_, z(pe(e)), 1)) : Q("", !0),
					Z("div", P_, [
						e.state === "failed" ? (Y(), X("button", {
							key: 0,
							class: "button button-secondary",
							type: "button",
							onClick: (t) => ue(e)
						}, z(w.value.retry), 9, F_)) : Q("", !0),
						e.state === "unknown" && e.resourceID !== null ? (Y(), X("button", {
							key: 1,
							class: "button button-secondary",
							type: "button",
							onClick: (t) => de(e)
						}, z(w.value.recheck), 9, I_)) : Q("", !0),
						e.state === "succeeded" || e.state === "failed" || e.state === "unknown" ? (Y(), X("button", {
							key: 2,
							class: "button button-quiet",
							type: "button",
							onClick: (t) => F(e)
						}, z(t.value === "en" ? "Remove from queue" : "从队列移除"), 9, L_)) : Q("", !0)
					]),
					e.imageURL ? (Y(), X("div", R_, [(Y(!0), X(J, null, q(Object.entries(zt(Ts)(e.imageURL, e.file.name)), (t) => (Y(), X("button", {
						key: t[0],
						class: "button button-quiet",
						type: "button",
						onClick: (n) => zt(ws)(t[1]).then((n) => e.copyState = n ? t[0] : "failed")
					}, [Si(z(t[0] === "url" ? w.value.copyURL : t[0] === "markdown" ? w.value.copyMarkdown : t[0] === "html" ? w.value.copyHTML : w.value.copyBBCode), 1), e.copyState === t[0] ? (Y(), X("span", B_, " · " + z(w.value.copied), 1)) : Q("", !0)], 8, z_))), 128)), e.copyState === "failed" ? (Y(), X("span", V_, z(w.value.copyFailed), 1)) : Q("", !0)])) : Q("", !0),
					e.imageURL ? (Y(), pi(Cs, {
						key: 3,
						url: e.imageURL,
						label: w.value.qr
					}, null, 8, ["url", "label"])) : Q("", !0)
				], 8, k_))), 128))])) : Q("", !0)
			])
		])], 8, ["disabled"]))], 64));
	}
}), W_ = {
	class: "usage-panel",
	"aria-labelledby": "usage-title"
}, G_ = { class: "usage-heading" }, K_ = { class: "sequence" }, q_ = { id: "usage-title" }, J_ = ["disabled"], Y_ = {
	key: 0,
	class: "status-line",
	role: "status"
}, X_ = {
	key: 1,
	class: "status-line error",
	role: "alert"
}, Z_ = /* @__PURE__ */ Kn({
	__name: "UsagePanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G(null), o = 0, s = !1, c = $(() => t.value === "en" ? {
			eyebrow: "Account capacity",
			title: "Usage at a glance",
			refresh: "Refresh",
			loading: "Reading authoritative usage...",
			error: "Usage is unavailable."
		} : {
			eyebrow: "账户容量",
			title: "用量概览",
			refresh: "刷新",
			loading: "正在读取权威用量...",
			error: "暂时无法读取用量。"
		});
		async function l() {
			if (!n.value || r.value) return;
			let e = o;
			r.value = !0, i.value = !1;
			try {
				let t = await fetch("/api/v1/me/stats", {
					credentials: "same-origin",
					headers: { Accept: "application/json" }
				});
				if (!t.ok) throw Error("usage request failed");
				let n = Go(await t.json());
				e === o && (a.value = n);
			} catch {
				if (e !== o) return;
				a.value = null, i.value = !0;
			} finally {
				e === o && (r.value = !1, s && (s = !1, l()));
			}
		}
		function u(e) {
			o++, s = !1, r.value = i.value = !1, a.value = null, n.value = !!e.detail?.authenticated, n.value && l();
		}
		function d(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function f() {
			r.value ? s = !0 : l();
		}
		return nr(() => {
			window.addEventListener("gfs:session", u), window.addEventListener("gfs:locale", d), window.addEventListener("gfs:resources-changed", f), document.getElementById("app-view")?.hidden === !1 && (n.value = !0, l());
		}), rr(() => {
			o++, window.removeEventListener("gfs:session", u), window.removeEventListener("gfs:locale", d), window.removeEventListener("gfs:resources-changed", f);
		}), (e, n) => (Y(), X("section", W_, [
			Z("header", G_, [Z("div", null, [Z("p", K_, z(c.value.eyebrow), 1), Z("h2", q_, z(c.value.title), 1)]), Z("button", {
				class: "button button-quiet",
				type: "button",
				disabled: r.value,
				onClick: l
			}, z(c.value.refresh), 9, J_)]),
			r.value && !a.value ? (Y(), X("p", Y_, z(c.value.loading), 1)) : Q("", !0),
			i.value ? (Y(), X("p", X_, z(c.value.error), 1)) : Q("", !0),
			a.value ? (Y(), pi(Nl, {
				key: 2,
				stats: a.value,
				locale: t.value
			}, null, 8, ["stats", "locale"])) : Q("", !0)
		]));
	}
}), Q_ = document.getElementById("upload-app");
ro(To).mount("#workspace-nav");
var $_ = document.getElementById("auth-app");
$_ && ro(mo).mount($_), window.dispatchEvent(new Event("gfs:auth-ready")), Q_ && ro(U_).mount(Q_);
var ev = document.getElementById("library-app");
ev && ro(mm).mount(ev);
var tv = document.getElementById("usage-app");
tv && ro(Z_).mount(tv);
var nv = document.getElementById("token-app");
nv && ro(Ug).mount(nv);
var rv = document.getElementById("recycle-app");
rv && ro(jm).mount(rv);
var iv = document.getElementById("share-app");
iv && ro(og).mount(iv);
var av = document.getElementById("admin-app");
av && ro(Gd).mount(av);
var ov = document.getElementById("public-app");
ov && /^\/s\/gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(location.pathname) ? ro(Oh).mount(ov) : ov && (location.pathname === "/" || /^\/r\/[A-Za-z0-9_-]{43}$/.test(location.pathname)) && ro(Nc).mount(ov);
