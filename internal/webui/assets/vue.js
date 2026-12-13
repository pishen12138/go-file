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
}, l = Object.prototype.hasOwnProperty, u = (e, t) => l.call(e, t), d = Array.isArray, f = (e) => x(e) === "[object Map]", p = (e) => x(e) === "[object Set]", m = (e) => x(e) === "[object Date]", h = (e) => typeof e == "function", g = (e) => typeof e == "string", _ = (e) => typeof e == "symbol", v = (e) => typeof e == "object" && !!e, y = (e) => (v(e) || h(e)) && h(e.then) && h(e.catch), b = Object.prototype.toString, x = (e) => b.call(e), S = (e) => x(e).slice(8, -1), C = (e) => x(e) === "[object Object]", w = (e) => g(e) && e !== "NaN" && e[0] !== "-" && "" + parseInt(e, 10) === e, ee = /* @__PURE__ */ e(",key,ref,ref_for,ref_key,onVnodeBeforeMount,onVnodeMounted,onVnodeBeforeUpdate,onVnodeUpdated,onVnodeBeforeUnmount,onVnodeUnmounted"), T = (e) => {
	let t = /* @__PURE__ */ Object.create(null);
	return ((n) => t[n] || (t[n] = e(n)));
}, te = /-\w/g, E = T((e) => e.replace(te, (e) => e.slice(1).toUpperCase())), ne = /\B([A-Z])/g, D = T((e) => e.replace(ne, "-$1").toLowerCase()), O = T((e) => e.charAt(0).toUpperCase() + e.slice(1)), k = T((e) => e ? `on${O(e)}` : ""), A = (e, t) => !Object.is(e, t), j = (e, ...t) => {
	for (let n = 0; n < e.length; n++) e[n](...t);
}, M = (e, t, n, r = !1) => {
	Object.defineProperty(e, t, {
		configurable: !0,
		enumerable: !1,
		writable: r,
		value: n
	});
}, N = (e) => {
	let t = parseFloat(e);
	return isNaN(t) ? e : t;
}, P, re = () => P ||= typeof globalThis < "u" ? globalThis : typeof self < "u" ? self : typeof window < "u" ? window : typeof global < "u" ? global : {};
function ie(e) {
	if (d(e)) {
		let t = {};
		for (let n = 0; n < e.length; n++) {
			let r = e[n], i = g(r) ? oe(r) : ie(r);
			if (i) for (let e in i) t[e] = i[e];
		}
		return t;
	}
	if (g(e) || v(e)) return e;
}
var F = /;(?![^(]*\))/g, I = /:([^]+)/, ae = /"(?:[^"\\]|\\[^])*"|'(?:[^'\\]|\\[^])*'|\\[^]|\/\*[^]*?\*\//g;
function oe(e) {
	let t = {};
	return e.replace(ae, (e) => e.startsWith("/*") ? "" : e).split(F).forEach((e) => {
		if (e) {
			let n = e.split(I);
			n.length > 1 && (t[n[0].trim()] = n[1].trim());
		}
	}), t;
}
function se(e) {
	let t = "";
	if (g(e)) t = e;
	else if (d(e)) for (let n = 0; n < e.length; n++) {
		let r = se(e[n]);
		r && (t += r + " ");
	}
	else if (v(e)) for (let n in e) e[n] && (t += n + " ");
	return t.trim();
}
var ce = /* @__PURE__ */ e("itemscope,allowfullscreen,formnovalidate,ismap,nomodule,novalidate,readonly");
function le(e) {
	return !!e || e === "";
}
function ue(e, t, n) {
	if (e.length !== t.length) return !1;
	let r = !0;
	for (let i = 0; r && i < e.length; i++) r = fe(e[i], t[i], n);
	return r;
}
function de(e, t, n) {
	if (e.size !== t.size) return !1;
	let r = Array.from(t), i = new Uint8Array(r.length);
	for (let t of e) {
		let e = -1;
		for (let a = 0; a < r.length; a++) if (!i[a] && fe(t, r[a], n)) {
			e = a;
			break;
		}
		if (e < 0) return !1;
		i[e] = 1;
	}
	return !0;
}
function L(e, t, n) {
	let r = f(e), i = f(t);
	if (r || i || (r = p(e), i = p(t), r || i)) return r && i ? de(e, t, n) : !1;
	if (Object.keys(e).length !== Object.keys(t).length) return !1;
	for (let r in e) {
		let i = e.hasOwnProperty(r), a = t.hasOwnProperty(r);
		if (i && !a || !i && a || !fe(e[r], t[r], n)) return !1;
	}
	return String(e) === String(t);
}
function R(e, t, n, r) {
	n ||= [/* @__PURE__ */ new Map(), /* @__PURE__ */ new Map()];
	let [i, a] = n;
	if (i.has(e) || a.has(t)) return i.get(e) === t && a.get(t) === e;
	i.set(e, t), a.set(t, e);
	let o = r(e, t, n);
	return i.delete(e), a.delete(t), o;
}
function fe(e, t, n) {
	if (e === t) return !0;
	let r = m(e), i = m(t);
	return r || i ? r && i ? e.getTime() === t.getTime() : !1 : (r = _(e), i = _(t), r || i ? e === t : (r = d(e), i = d(t), r || i ? r && i ? R(e, t, n, ue) : !1 : (r = v(e), i = v(t), r || i ? !r || !i ? !1 : R(e, t, n, L) : String(e) === String(t))));
}
function pe(e, t) {
	return e.findIndex((e) => fe(e, t));
}
var me = (e) => !!(e && e.__v_isRef === !0), z = (e) => g(e) ? e : e == null ? "" : d(e) || v(e) && (e.toString === b || !h(e.toString)) ? me(e) ? z(e.value) : JSON.stringify(e, he, 2) : String(e), he = (e, t) => me(t) ? he(e, t.value) : f(t) ? { [`Map(${t.size})`]: [...t.entries()].reduce((e, [t, n], r) => (e[ge(t, r) + " =>"] = n, e), {}) } : p(t) ? { [`Set(${t.size})`]: [...t.values()].map((e) => ge(e)) } : _(t) ? ge(t) : v(t) && !d(t) && !C(t) ? String(t) : t, ge = (e, t = "") => _(e) ? `Symbol(${e.description ?? t})` : e, _e, ve = class {
	constructor(e = !1) {
		this.detached = e, this._active = !0, this._on = 0, this.effects = [], this.cleanups = [], this._isPaused = !1, this._warnOnRun = !0, this.__v_skip = !0, !e && _e && (_e.active ? (this.parent = _e, this.index = (_e.scopes || (_e.scopes = [])).push(this) - 1) : (this._active = !1, this._warnOnRun = !1));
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
			let t = _e;
			try {
				return _e = this, e();
			} finally {
				_e = t;
			}
		}
	}
	on() {
		++this._on === 1 && (this.prevScope = _e, _e = this);
	}
	off() {
		if (this._on > 0 && --this._on === 0) {
			if (_e === this) _e = this.prevScope;
			else {
				let e = _e;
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
}, B, ye = /* @__PURE__ */ new WeakSet(), be = class {
	constructor(e) {
		this.fn = e, this.deps = void 0, this.depsTail = void 0, this.flags = 5, this.next = void 0, this.cleanup = void 0, this.scheduler = void 0, _e && (_e.active ? _e.effects.push(this) : this.flags &= -2);
	}
	pause() {
		this.flags |= 64;
	}
	resume() {
		this.flags & 64 && (this.flags &= -65, ye.has(this) && (ye.delete(this), this.trigger()));
	}
	notify() {
		this.flags & 2 && !(this.flags & 32) || this.flags & 8 || Ce(this);
	}
	run() {
		if (!(this.flags & 1)) return this.fn();
		this.flags |= 2, Pe(this), H(this);
		let e = B, t = Ae;
		B = this, Ae = !0;
		try {
			return this.fn();
		} finally {
			U(this), B = e, Ae = t, this.flags &= -3;
		}
	}
	stop() {
		if (this.flags & 1) {
			for (let e = this.deps; e; e = e.nextDep) Oe(e);
			this.deps = this.depsTail = void 0, Pe(this), this.onStop && this.onStop(), this.flags &= -2;
		}
	}
	trigger() {
		this.flags & 64 ? ye.add(this) : this.scheduler ? this.scheduler() : this.runIfDirty();
	}
	runIfDirty() {
		Ee(this) && this.run();
	}
	get dirty() {
		return Ee(this);
	}
}, V = 0, xe, Se;
function Ce(e, t = !1) {
	e.flags |= 8, t ? (e.next = Se, Se = e) : (e.next = xe, xe = e);
}
function we() {
	V++;
}
function Te() {
	if (--V > 0) return;
	if (Se) {
		let e = Se;
		for (Se = void 0; e;) {
			let t = e.next;
			e.next = void 0, e.flags &= -9, e = t;
		}
	}
	let e;
	for (; xe;) {
		let t = xe;
		for (xe = void 0; t;) {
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
function H(e) {
	for (let t = e.deps; t; t = t.nextDep) t.version = -1, t.prevActiveLink = t.dep.activeLink, t.dep.activeLink = t;
}
function U(e) {
	let t, n = e.depsTail, r = n;
	for (; r;) {
		let e = r.prevDep;
		r.version === -1 ? (r === n && (n = e), Oe(r), ke(r)) : t = r, r.dep.activeLink = r.prevActiveLink, r.prevActiveLink = void 0, r = e;
	}
	e.deps = t, e.depsTail = n;
}
function Ee(e) {
	for (let t = e.deps; t; t = t.nextDep) if (t.dep.version !== t.version || t.dep.computed && (De(t.dep.computed) || t.dep.version !== t.version)) return !0;
	return !!e._dirty;
}
function De(e) {
	if (e.flags & 4 && !(e.flags & 16) || (e.flags &= -17, e.globalVersion === Fe) || (e.globalVersion = Fe, !e.isSSR && e.flags & 128 && (!e.deps && !e._dirty || !Ee(e)))) return;
	e.flags |= 2;
	let t = e.dep, n = B, r = Ae;
	B = e, Ae = !0;
	try {
		H(e);
		let n = e.fn(e._value);
		(t.version === 0 || A(n, e._value)) && (e.flags |= 128, e._value = n, t.version++);
	} catch (e) {
		throw t.version++, e;
	} finally {
		B = n, Ae = r, U(e), e.flags &= -3;
	}
}
function Oe(e, t = !1) {
	let { dep: n, prevSub: r, nextSub: i } = e;
	if (r && (r.nextSub = i, e.prevSub = void 0), i && (i.prevSub = r, e.nextSub = void 0), n.subs === e && (n.subs = r, !r && n.computed)) {
		n.computed.flags &= -5;
		for (let e = n.computed.deps; e; e = e.nextDep) Oe(e, !0);
	}
	!t && !--n.sc && n.map && n.map.delete(n.key);
}
function ke(e) {
	let { prevDep: t, nextDep: n } = e;
	t && (t.nextDep = n, e.prevDep = void 0), n && (n.prevDep = t, e.nextDep = void 0);
}
var Ae = !0, je = [];
function Me() {
	je.push(Ae), Ae = !1;
}
function Ne() {
	let e = je.pop();
	Ae = e === void 0 || e;
}
function Pe(e) {
	let { cleanup: t } = e;
	if (e.cleanup = void 0, t) {
		let e = B;
		B = void 0;
		try {
			t();
		} finally {
			B = e;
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
		if (!B || !Ae || B === this.computed) return;
		let t = this.activeLink;
		if (t === void 0 || t.sub !== B) t = this.activeLink = new Ie(B, this), B.deps ? (t.prevDep = B.depsTail, B.depsTail.nextDep = t, B.depsTail = t) : B.deps = B.depsTail = t, Re(t);
		else if (t.version === -1 && (t.version = this.version, t.nextDep)) {
			let e = t.nextDep;
			e.prevDep = t.prevDep, t.prevDep && (t.prevDep.nextDep = e), t.prevDep = B.depsTail, t.nextDep = void 0, B.depsTail.nextDep = t, B.depsTail = t, B.deps === t && (B.deps = e);
		}
		return t;
	}
	trigger(e) {
		this.version++, Fe++, this.notify(e);
	}
	notify(e) {
		we();
		try {
			for (let e = this.subs; e; e = e.prevSub) e.sub.notify() && e.sub.dep.notify();
		} finally {
			Te();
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
	if (Ae && B) {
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
	if (we(), t === "clear") o.forEach(s);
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
	Te();
}
function Ge(e) {
	let t = /* @__PURE__ */ W(e);
	return t === e || (Ue(t, "iterate", He), /* @__PURE__ */ At(e)) ? t : /* @__PURE__ */ kt(e) ? /* @__PURE__ */ Ot(e) ? t.map((e) => Pt(Nt(e))) : t.map(Pt) : t.map(Nt);
}
function Ke(e) {
	return Ue(e = /* @__PURE__ */ W(e), "iterate", He), e;
}
function qe(e, t) {
	return /* @__PURE__ */ kt(e) ? Pt(/* @__PURE__ */ Ot(e) ? Nt(t) : t) : Nt(t);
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
		return s ? Nt(t) : t;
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
	let r = /* @__PURE__ */ W(e);
	Ue(r, "iterate", He);
	let i = r[t](...n);
	return (i === -1 || i === !1) && /* @__PURE__ */ jt(n[0]) ? (n[0] = /* @__PURE__ */ W(n[0]), r[t](...n)) : i;
}
function et(e, t, n = []) {
	Me(), we();
	let r = (/* @__PURE__ */ W(e))[t].apply(e, n);
	return Te(), Ne(), r;
}
var tt = /* @__PURE__ */ e("__proto__,__v_isRef,__isVue"), nt = new Set(/* @__PURE__ */ Object.getOwnPropertyNames(Symbol).filter((e) => e !== "arguments" && e !== "caller").map((e) => Symbol[e]).filter(_));
function rt(e) {
	_(e) || (e = String(e));
	let t = /* @__PURE__ */ W(this);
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
		let o = Reflect.get(e, t, /* @__PURE__ */ Ft(e) ? e : n);
		if ((_(t) ? nt.has(t) : tt(t)) || (r || Ue(e, "get", t), i)) return o;
		if (/* @__PURE__ */ Ft(o)) {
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
			if (!/* @__PURE__ */ At(n) && !/* @__PURE__ */ kt(n) && (i = /* @__PURE__ */ W(i), n = /* @__PURE__ */ W(n)), !a && /* @__PURE__ */ Ft(i) && !/* @__PURE__ */ Ft(n)) return e || (i.value = n), !0;
		}
		let o = a ? Number(t) < e.length : u(e, t), s = Reflect.set(e, t, n, /* @__PURE__ */ Ft(e) ? e : r);
		return e === /* @__PURE__ */ W(r) && s && (o ? A(n, i) && We(e, "set", t, n, i) : We(e, "add", t, n)), s;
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
		let i = this.__v_raw, a = /* @__PURE__ */ W(i), o = f(a), c = e === "entries" || e === Symbol.iterator && o, l = e === "keys" && o, u = i[e](...r), d = n ? ut : t ? Pt : Nt;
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
			let r = this.__v_raw, i = /* @__PURE__ */ W(r), a = /* @__PURE__ */ W(n);
			e || (A(n, a) && Ue(i, "get", n), Ue(i, "get", a));
			let { has: o } = dt(i), s = t ? ut : e ? Pt : Nt;
			if (o.call(i, n)) return s(r.get(n));
			if (o.call(i, a)) return s(r.get(a));
			r !== i && r.get(n);
		},
		get size() {
			let t = this.__v_raw;
			return !e && Ue(/* @__PURE__ */ W(t), "iterate", Be), t.size;
		},
		has(t) {
			let n = this.__v_raw, r = /* @__PURE__ */ W(n), i = /* @__PURE__ */ W(t);
			return e || (A(t, i) && Ue(r, "has", t), Ue(r, "has", i)), t === i ? n.has(t) : n.has(t) || n.has(i);
		},
		forEach(n, r) {
			let i = this, a = i.__v_raw, o = /* @__PURE__ */ W(a), s = t ? ut : e ? Pt : Nt;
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
			let n = /* @__PURE__ */ W(this), r = dt(n), i = /* @__PURE__ */ W(e), a = !t && !/* @__PURE__ */ At(e) && !/* @__PURE__ */ kt(e) ? i : e;
			return r.has.call(n, a) || A(e, a) && r.has.call(n, e) || A(i, a) && r.has.call(n, i) || (n.add(a), We(n, "add", a, a)), this;
		},
		set(e, n) {
			t || /* @__PURE__ */ At(n) || /* @__PURE__ */ kt(n) || (n = /* @__PURE__ */ W(n));
			let r = /* @__PURE__ */ W(this), { has: i, get: a } = dt(r), o = i.call(r, e);
			o ||= (e = /* @__PURE__ */ W(e), i.call(r, e));
			let s = a.call(r, e);
			return r.set(e, n), o ? A(n, s) && We(r, "set", e, n, s) : We(r, "add", e, n), this;
		},
		delete(e) {
			let t = /* @__PURE__ */ W(this), { has: n, get: r } = dt(t), i = n.call(t, e);
			i ||= (e = /* @__PURE__ */ W(e), n.call(t, e));
			let a = r ? r.call(t, e) : void 0, o = t.delete(e);
			return i && We(t, "delete", e, void 0, a), o;
		},
		clear() {
			let e = /* @__PURE__ */ W(this), t = e.size !== 0, n = e.clear();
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
function W(e) {
	let t = e && e.__v_raw;
	return t ? /* @__PURE__ */ W(t) : e;
}
function Mt(e) {
	return !u(e, "__v_skip") && Object.isExtensible(e) && M(e, "__v_skip", !0), e;
}
var Nt = (e) => v(e) ? /* @__PURE__ */ wt(e) : e, Pt = (e) => v(e) ? /* @__PURE__ */ Et(e) : e;
// @__NO_SIDE_EFFECTS__
function Ft(e) {
	return e ? e.__v_isRef === !0 : !1;
}
// @__NO_SIDE_EFFECTS__
function G(e) {
	return It(e, !1);
}
function It(e, t) {
	return /* @__PURE__ */ Ft(e) ? e : new Lt(e, t);
}
var Lt = class {
	constructor(e, t) {
		this.dep = new Le(), this.__v_isRef = !0, this.__v_isShallow = !1, this._rawValue = t ? e : /* @__PURE__ */ W(e), this._value = t ? e : Nt(e), this.__v_isShallow = t;
	}
	get value() {
		return this.dep.track(), this._value;
	}
	set value(e) {
		let t = this._rawValue, n = this.__v_isShallow || /* @__PURE__ */ At(e) || /* @__PURE__ */ kt(e);
		e = n ? e : /* @__PURE__ */ W(e), A(e, t) && (this._rawValue = e, this._value = n ? e : Nt(e), this.dep.trigger());
	}
};
function Rt(e) {
	return /* @__PURE__ */ Ft(e) ? e.value : e;
}
var zt = {
	get: (e, t, n) => t === "__v_raw" ? e : Rt(Reflect.get(e, t, n)),
	set: (e, t, n, r) => {
		let i = e[t];
		return /* @__PURE__ */ Ft(i) && !/* @__PURE__ */ Ft(n) ? (i.value = n, !0) : Reflect.set(e, t, n, r);
	}
};
function Bt(e) {
	return /* @__PURE__ */ Ot(e) ? e : new Proxy(e, zt);
}
var Vt = class {
	constructor(e, t, n) {
		this.fn = e, this.setter = t, this._value = void 0, this.dep = new Le(this), this.__v_isRef = !0, this.deps = void 0, this.depsTail = void 0, this.flags = 16, this.globalVersion = Fe - 1, this.next = void 0, this.effect = this, this.__v_isReadonly = !t, this.isSSR = n;
	}
	notify() {
		if (this.flags |= 16, !(this.flags & 8) && B !== this) return Ce(this, !0), !0;
	}
	get value() {
		let e = this.dep.track();
		return De(this), e && (e.version = this.dep.version), this._value;
	}
	set value(e) {
		this.setter && this.setter(e);
	}
};
// @__NO_SIDE_EFFECTS__
function Ht(e, t, n = !1) {
	let r, i;
	return h(e) ? r = e : (r = e.get, i = e.set), new Vt(r, i, n);
}
function Ut(e, t = Infinity, n) {
	if (t <= 0 || !v(e) || e.__v_skip || (n ||= /* @__PURE__ */ new Map(), (n.get(e) || 0) >= t)) return e;
	if (n.set(e, t), t--, /* @__PURE__ */ Ft(e)) Ut(e.value, t, n);
	else if (d(e)) for (let r = 0; r < e.length; r++) Ut(e[r], t, n);
	else if (p(e) || f(e)) e.forEach((e) => {
		Ut(e, t, n);
	});
	else if (C(e)) {
		for (let r in e) Ut(e[r], t, n);
		for (let r of Object.getOwnPropertySymbols(e)) Object.prototype.propertyIsEnumerable.call(e, r) && Ut(e[r], t, n);
	}
	return e;
}
// node_modules/@vue/runtime-core/dist/runtime-core.esm-bundler.js
function Wt(e, t, n, r) {
	try {
		return r ? e(...r) : e();
	} catch (e) {
		Kt(e, t, n);
	}
}
function Gt(e, t, n, r) {
	if (h(e)) {
		let i = Wt(e, t, n, r);
		return i && y(i) && i.catch((e) => {
			Kt(e, t, n);
		}), i;
	}
	if (d(e)) {
		let i = [];
		for (let a = 0; a < e.length; a++) i.push(Gt(e[a], t, n, r));
		return i;
	}
}
function Kt(e, n, r, i = !0) {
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
			Me(), Wt(o, null, 10, [
				e,
				i,
				a
			]), Ne();
			return;
		}
	}
	qt(e, r, a, i, s);
}
function qt(e, t, n, r = !0, i = !1) {
	if (i) throw e;
	console.error(e);
}
var Jt = [], Yt = -1, Xt = [], Zt = null, Qt = 0, $t = /* @__PURE__ */ Promise.resolve(), en = null;
function tn(e) {
	let t = en || $t;
	return e ? t.then(this ? e.bind(this) : e) : t;
}
function nn(e) {
	let t = Yt + 1, n = Jt.length;
	for (; t < n;) {
		let r = t + n >>> 1, i = Jt[r], a = ln(i);
		a < e || a === e && i.flags & 2 ? t = r + 1 : n = r;
	}
	return t;
}
function rn(e) {
	if (!(e.flags & 1)) {
		let t = ln(e), n = Jt[Jt.length - 1];
		!n || !(e.flags & 2) && t >= ln(n) ? Jt.push(e) : Jt.splice(nn(t), 0, e), e.flags |= 1, an();
	}
}
function an() {
	en ||= $t.then(un);
}
function on(e) {
	if (!d(e)) Zt && e.id === -1 ? Zt.splice(Qt + 1, 0, e) : e.flags & 1 || (Xt.push(e), e.flags |= 1);
	else for (let t = 0; t < e.length; t++) Xt.push(e[t]);
	an();
}
function sn(e, t, n = Yt + 1) {
	for (; n < Jt.length; n++) {
		let t = Jt[n];
		if (t && t.flags & 2) {
			if (e && t.id !== e.uid) continue;
			Jt.splice(n, 1), n--, t.flags & 4 && (t.flags &= -2), t(), t.flags & 4 || (t.flags &= -2);
		}
	}
}
function cn(e) {
	if (Xt.length) {
		let e = [...new Set(Xt)].sort((e, t) => ln(e) - ln(t));
		if (Xt.length = 0, Zt) {
			for (let t = 0; t < e.length; t++) Zt.push(e[t]);
			return;
		}
		for (Zt = e, Qt = 0; Qt < Zt.length; Qt++) {
			let e = Zt[Qt];
			e.flags & 4 && (e.flags &= -2), e.flags & 8 || e(), e.flags &= -2;
		}
		Zt = null, Qt = 0;
	}
}
var ln = (e) => e.id == null ? e.flags & 2 ? -1 : Infinity : e.id;
function un(e) {
	try {
		for (Yt = 0; Yt < Jt.length; Yt++) {
			let e = Jt[Yt];
			e && !(e.flags & 8) && (e.flags & 4 && (e.flags &= -2), Wt(e, e.i, e.i ? 15 : 14), e.flags & 4 || (e.flags &= -2));
		}
	} finally {
		for (; Yt < Jt.length; Yt++) {
			let e = Jt[Yt];
			e && (e.flags &= -2);
		}
		Yt = -1, Jt.length = 0, cn(e), en = null, (Jt.length || Xt.length) && un(e);
	}
}
var dn = null, fn = null;
function pn(e) {
	let t = dn;
	return dn = e, fn = e && e.type.__scopeId || null, t;
}
function mn(e, t = dn, n) {
	if (!t || e._n) return e;
	let r = (...n) => {
		r._d && Yr(-1);
		let i = pn(t), a = Gr.length, o;
		try {
			o = e(...n);
		} finally {
			for (let e = Gr.length; e > a; e--) qr();
			pn(i), r._d && Yr(1);
		}
		return o;
	};
	return r._n = !0, r._c = !0, r._d = !0, r;
}
function K(e, n) {
	if (dn === null) return e;
	let r = ki(dn), i = e.dirs ||= [];
	for (let e = 0; e < n.length; e++) {
		let [a, o, s, c = t] = n[e];
		a && (h(a) && (a = {
			mounted: a,
			updated: a
		}), a.deep && Ut(o), i.push({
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
function hn(e, t, n, r) {
	let i = e.dirs, a = t && t.dirs;
	for (let o = 0; o < i.length; o++) {
		let s = i[o];
		a && (s.oldValue = a[o].value);
		let c = s.dir[r];
		c && (Me(), Gt(c, n, 8, [
			e.el,
			s,
			e,
			t
		]), Ne());
	}
}
var gn = /* @__PURE__ */ new WeakMap(), _n = /* @__PURE__ */ Symbol("_vte"), vn = (e) => e.__isTeleport, yn = (e) => e && (e.disabled || e.disabled === ""), bn = (e) => e && (e.defer || e.defer === ""), xn = (e) => typeof SVGElement < "u" && e instanceof SVGElement, Sn = (e) => typeof MathMLElement == "function" && e instanceof MathMLElement, Cn = (e, t) => {
	let n = e && e.to;
	return g(n) ? t ? t(n) : null : n;
}, wn = {
	name: "Teleport",
	__isTeleport: !0,
	process(e, t, n, r, i, a, o, s, c, l) {
		let { mc: u, pc: d, pbc: f, o: { insert: p, querySelector: m, createText: h, createComment: g, parentNode: _ } } = l, v = yn(t.props), { dynamicChildren: y } = t, b = (e, t, n) => {
			e.shapeFlag & 16 && u(e.children, t, n, i, a, o, s, c);
		}, x = (e = t) => {
			let n = yn(e.props), r = e.target = Cn(e.props, m), a = kn(r, e, h, p);
			r && (o !== "svg" && xn(r) ? o = "svg" : o !== "mathml" && Sn(r) && (o = "mathml"), i && i.isCE && (i.ce._teleportTargets || (i.ce._teleportTargets = /* @__PURE__ */ new Set())).add(r), n || (b(e, r, a), On(e, !1)));
		}, S = (e) => {
			let t = () => {
				if (gn.get(e) === t) {
					if (gn.delete(e), yn(e.props)) {
						let t = _(e.el) || n;
						b(e, t, e.anchor), On(e, !0);
					}
					x(e);
				}
			};
			gn.set(e, t), kr(t, a);
		};
		if (e == null) {
			let e = t.el = h(""), i = t.anchor = h("");
			if (p(e, n, r), p(i, n, r), bn(t.props) || a && a.pendingBranch) {
				S(t);
				return;
			}
			v && (b(t, n, i), On(t, !0)), x();
		} else {
			t.el = e.el;
			let r = t.anchor = e.anchor, u = gn.get(e);
			if (u) {
				u.flags |= 8, gn.delete(e), S(t);
				return;
			}
			t.targetStart = e.targetStart;
			let p = t.target = e.target, h = t.targetAnchor = e.targetAnchor, g = yn(e.props), _ = g ? n : p, b = g ? r : h;
			if (o === "svg" || xn(p) ? o = "svg" : (o === "mathml" || Sn(p)) && (o = "mathml"), y ? (f(e.dynamicChildren, y, _, i, a, o, s), Fr(e, t, !0)) : c || d(e, t, _, b, i, a, o, s, !1), v) g ? t.props && e.props && t.props.to !== e.props.to && (t.props.to = e.props.to) : Tn(t, n, r, l, 1);
			else if ((t.props && t.props.to) !== (e.props && e.props.to)) {
				let e = Cn(t.props, m);
				e && (t.target = e, Tn(t, e, null, l, 0));
			} else g && Tn(t, p, h, l, 1);
			On(t, v);
		}
	},
	remove(e, t, n, { um: r, o: { remove: i } }, a) {
		let { shapeFlag: o, children: s, anchor: c, targetStart: l, targetAnchor: u, target: d, props: f } = e, p = yn(f), m = a || !p, h = gn.get(e);
		if (h && (h.flags |= 8, gn.delete(e)), d && (i(l), i(u)), a && i(c), !h && (p || d) && o & 16) for (let e = 0; e < s.length; e++) {
			let i = s[e];
			r(i, t, n, m, !!i.dynamicChildren);
		}
	},
	move: Tn,
	hydrate: En
};
function Tn(e, t, n, { o: { insert: r }, m: i }, a = 2) {
	a === 0 && r(e.targetAnchor, t, n);
	let { el: o, anchor: s, shapeFlag: c, children: l, props: u } = e, d = a === 2;
	if (d && r(o, t, n), !gn.has(e) && (!d || yn(u)) && c & 16) for (let e = 0; e < l.length; e++) i(l[e], t, n, 2);
	d && r(s, t, n);
}
function En(e, t, n, r, i, a, { o: { nextSibling: o, parentNode: s, querySelector: c, insert: l, createText: u } }, d) {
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
	let m = t.target = Cn(t.props, c), h = yn(t.props);
	if (m) {
		let c = m._lpa || m.firstChild;
		t.shapeFlag & 16 && (h ? (p(e, t), f(m, c), t.targetAnchor || kn(m, t, u, l, s(e) === m ? e : null)) : (t.anchor = o(e), f(m, c), t.targetAnchor || kn(m, t, u, l), d(c && o(c), t, m, n, r, i, a))), On(t, h);
	} else h && t.shapeFlag & 16 && (p(e, t), t.targetStart = e, t.targetAnchor = o(e));
	return t.anchor && o(t.anchor);
}
var Dn = wn;
function On(e, t) {
	let n = e.ctx;
	if (n && n.ut) {
		let r, i;
		for (t ? (r = e.el, i = e.anchor) : (r = e.targetStart, i = e.targetAnchor); r && r !== i;) r.nodeType === 1 && r.setAttribute("data-v-owner", n.uid), r = r.nextSibling;
		n.ut();
	}
}
function kn(e, t, n, r, i = null) {
	let a = t.targetStart = n(""), o = t.targetAnchor = n("");
	return a[_n] = o, e && (r(a, e, i), r(o, e, i)), o;
}
var An = /* @__PURE__ */ Symbol("_leaveCb");
function jn(e) {
	let t = e[0];
	if (e.length > 1) {
		for (let n of e) if (n.type !== Ur) {
			t = n;
			break;
		}
	}
	return t;
}
function Mn(e) {
	if (!Vn(e)) return vn(e.type) && e.children ? jn(e.children) : e;
	if (e.component) return e.component.subTree;
	let { shapeFlag: t, children: n } = e;
	if (n) {
		if (t & 16) return n[0];
		if (t & 32 && h(n.default)) return n.default();
	}
}
function Nn(e, t) {
	if (e.shapeFlag & 6 && e.component) {
		e.transition = t;
		let n = e.component.subTree;
		Nn(vn(n.type) && Mn(n) || n, t);
	} else e.shapeFlag & 128 ? (e.ssContent.transition = t.clone(e.ssContent), e.ssFallback.transition = t.clone(e.ssFallback)) : e.transition = t;
}
// @__NO_SIDE_EFFECTS__
function Pn(e, t) {
	return h(e) ? /* @__PURE__ */ s({ name: e.name }, t, { setup: e }) : e;
}
function Fn(e) {
	e.ids = [
		e.ids[0] + e.ids[2]++ + "-",
		0,
		0
	];
}
function In(e, t) {
	let n;
	return !!((n = Object.getOwnPropertyDescriptor(e, t)) && !n.configurable);
}
var Ln = /* @__PURE__ */ new WeakMap();
function Rn(e, n, r, a, o = !1) {
	if (d(e)) {
		e.forEach((e, t) => Rn(e, n && (d(n) ? n[t] : n), r, a, o));
		return;
	}
	if (Bn(a) && !o) {
		a.shapeFlag & 512 && a.type.__asyncResolved && a.component.subTree.component && Rn(e, n, r, a.component.subTree);
		return;
	}
	let s = a.shapeFlag & 4 ? ki(a.component) : a.el, l = o ? null : s, { i: f, r: p } = e, m = n && n.r, _ = f.refs === t ? f.refs = {} : f.refs, v = f.setupState, y = /* @__PURE__ */ W(v), b = v === t ? i : (e) => !In(_, e) && u(y, e), x = (e, t) => !(t && In(_, t));
	if (m != null && m !== p) {
		if (zn(n), g(m)) _[m] = null, b(m) && (v[m] = null);
		else if (/* @__PURE__ */ Ft(m)) {
			let e = n;
			x(m, e.k) && (m.value = null), e.k && (_[e.k] = null);
		}
	}
	if (h(p)) Wt(p, f, 12, [l, _]);
	else {
		let t = g(p), n = /* @__PURE__ */ Ft(p);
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
					i(), Ln.delete(e);
				};
				t.id = -1, Ln.set(e, t), kr(t, r);
			} else zn(e), i();
		}
	}
}
function zn(e) {
	let t = Ln.get(e);
	t && (t.flags |= 8, Ln.delete(e));
}
re().requestIdleCallback, re().cancelIdleCallback;
var Bn = (e) => !!e.type.__asyncLoader, Vn = (e) => e.type.__isKeepAlive;
function Hn(e, t, n = gi, r = !1) {
	if (n) {
		let i = n[e] || (n[e] = []), a = t.__weh ||= (...r) => {
			Me();
			let i = yi(n), a = Gt(t, n, e, r);
			return i(), Ne(), a;
		};
		return r ? i.unshift(a) : i.push(a), a;
	}
}
var Un = (e) => (t, n = gi) => {
	Si && e !== "sp" || Hn(e, (...e) => t(...e), n);
}, Wn = Un("m"), Gn = Un("bum"), Kn = /* @__PURE__ */ Symbol.for("v-ndc");
function q(e, t, n, r) {
	let i, a = n && n[r], o = d(e);
	if (o || g(e)) {
		let n = o && /* @__PURE__ */ Ot(e), r = !1, s = !1;
		n && (r = !/* @__PURE__ */ At(e), s = /* @__PURE__ */ kt(e), e = Ke(e)), i = Array(e.length);
		for (let n = 0, o = e.length; n < o; n++) i[n] = t(r ? s ? Pt(Nt(e[n])) : Nt(e[n]) : e[n], n, void 0, a && a[n]);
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
var qn = (e) => e ? xi(e) ? ki(e) : qn(e.parent) : null, Jn = /* @__PURE__ */ s(/* @__PURE__ */ Object.create(null), {
	$: (e) => e,
	$el: (e) => e.vnode.el,
	$data: (e) => e.data,
	$props: (e) => e.props,
	$attrs: (e) => e.attrs,
	$slots: (e) => e.slots,
	$refs: (e) => e.refs,
	$parent: (e) => qn(e.parent),
	$root: (e) => qn(e.root),
	$host: (e) => e.ce,
	$emit: (e) => e.emit,
	$options: (e) => e.type,
	$forceUpdate: (e) => e.f ||= () => {
		rn(e.update);
	},
	$nextTick: (e) => e.n ||= tn.bind(e.proxy),
	$watch: (e) => r
}), Yn = (e, n) => e !== t && !e.__isScriptSetup && u(e, n), Xn = {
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
			else if (Yn(i, n)) return s[n] = 1, i[n];
			else if (u(o, n)) return s[n] = 3, o[n];
			else if (r !== t && u(r, n)) return s[n] = 4, r[n];
			else s[n] = 0;
		}
		let d = Jn[n], f, p;
		if (d) return n === "$attrs" && Ue(e.attrs, "get", ""), d(e);
		if ((f = c.__cssModules) && (f = f[n])) return f;
		if (r !== t && u(r, n)) return s[n] = 4, r[n];
		if (p = l.config.globalProperties, u(p, n)) return p[n];
	},
	set({ _: e }, t, n) {
		let { data: r, setupState: i, ctx: a } = e;
		return Yn(i, t) ? (i[t] = n, !0) : u(e.props, t) || t[0] === "$" && t.slice(1) in e ? !1 : (a[t] = n, !0);
	},
	has({ _: { data: e, setupState: t, accessCache: n, ctx: r, appContext: i, props: a, type: o } }, s) {
		let c;
		return !!(n[s] || Yn(t, s) || u(a, s) || u(r, s) || u(Jn, s) || u(i.config.globalProperties, s) || (c = o.__cssModules) && c[s]);
	},
	defineProperty(e, t, n) {
		return n.get == null ? u(n, "value") && this.set(e, t, n.value, null) : e._.accessCache[t] = 0, Reflect.defineProperty(e, t, n);
	}
};
function Zn() {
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
var Qn = 0;
function $n(e, t) {
	return function(n, r = null) {
		h(n) || (n = s({}, n)), r != null && !v(r) && (r = null);
		let i = Zn(), a = /* @__PURE__ */ new WeakSet(), o = [], c = !1, l = i.app = {
			_uid: Qn++,
			_component: n,
			_props: r,
			_container: null,
			_context: i,
			_instance: null,
			version: Mi,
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
					let u = l._ceVNode || ni(n, r);
					return u.appContext = i, s === !0 ? s = "svg" : s === !1 && (s = void 0), o && t ? t(u, a) : e(u, a, s), c = !0, l._container = a, a.__vue_app__ = l, ki(u.component);
				}
			},
			onUnmount(e) {
				o.push(e);
			},
			unmount() {
				c && (Gt(o, l._instance, 16), e(null, l._container), delete l._container.__vue_app__);
			},
			provide(e, t) {
				return i.provides[e] = t, l;
			},
			runWithContext(e) {
				let t = er;
				er = l;
				try {
					return e();
				} finally {
					er = t;
				}
			}
		};
		return l;
	};
}
var er = null, tr = (e, t) => t === "modelValue" || t === "model-value" ? e.modelModifiers : e[`${t}Modifiers`] || e[`${E(t)}Modifiers`] || e[`${D(t)}Modifiers`];
function nr(e, n, ...r) {
	if (e.isUnmounted) return;
	let i = e.vnode.props || t, a = r, o = n.startsWith("update:"), s = o && tr(i, n.slice(7));
	s && (s.trim && (a = r.map((e) => g(e) ? e.trim() : e)), s.number && (a = a.map(N)));
	let c, l = i[c = k(n)] || i[c = k(E(n))];
	!l && o && (l = i[c = k(D(n))]), l && Gt(l, e, 6, a);
	let u = i[c + "Once"];
	if (u) {
		if (!e.emitted) e.emitted = {};
		else if (e.emitted[c]) return;
		e.emitted[c] = !0, Gt(u, e, 6, a);
	}
}
function rr(e, t, n = !1) {
	let r = t.emitsCache, i = r.get(e);
	if (i !== void 0) return i;
	let a = e.emits, o = {};
	return a ? (d(a) ? a.forEach((e) => o[e] = null) : s(o, a), v(e) && r.set(e, o), o) : (v(e) && r.set(e, null), null);
}
function ir(e, t) {
	return !e || !a(t) ? !1 : (t = t.slice(2), t = t === "Once" ? t : t.replace(/Once$/, ""), u(e, t[0].toLowerCase() + t.slice(1)) || u(e, D(t)) || u(e, t));
}
function ar(e) {
	let { type: t, vnode: n, proxy: r, withProxy: i, propsOptions: [a], slots: s, attrs: c, emit: l, render: u, renderCache: d, props: f, data: p, setupState: m, ctx: h, inheritAttrs: g } = e, _ = pn(e), v, y;
	try {
		if (n.shapeFlag & 4) {
			let e = i || r, t = e;
			v = ci(u.call(t, e, d, f, m, p, h)), y = c;
		} else {
			let e = t;
			v = ci(e.length > 1 ? e(f, {
				attrs: c,
				slots: s,
				emit: l
			}) : e(f, null)), y = t.props ? c : or(c);
		}
	} catch (t) {
		Gr.length = 0, Kt(t, e, 1), v = ni(Ur);
	}
	let b = v;
	if (y && g !== !1) {
		let e = Object.keys(y), { shapeFlag: t } = b;
		e.length && t & 7 && (a && e.some(o) && (y = sr(y, a)), b = ai(b, y, !1, !0));
	}
	return n.dirs && (b = ai(b, null, !1, !0), b.dirs = b.dirs ? b.dirs.concat(n.dirs) : n.dirs), n.transition && Nn(vn(b.type) && Mn(b) || b, n.transition), v = b, pn(_), v;
}
var or = (e) => {
	let t;
	for (let n in e) (n === "class" || n === "style" || a(n)) && ((t ||= {})[n] = e[n]);
	return t;
}, sr = (e, t) => {
	let n = {};
	for (let r in e) o(r) && r.slice(9) in t || (n[r] = e[r]);
	return n;
};
function cr(e, t, n) {
	let { props: r, children: i, component: a } = e, { props: o, children: s, patchFlag: c } = t, l = a.emitsOptions;
	if (t.dirs || t.transition) return !0;
	if (n && c >= 0) {
		if (c & 1024) return !0;
		if (c & 16) return r ? lr(r, o, l) : !!o;
		if (c & 8) {
			let e = t.dynamicProps;
			for (let t = 0; t < e.length; t++) {
				let n = e[t];
				if (ur(o, r, n) && !ir(l, n)) return !0;
			}
		}
	} else return (i || s) && (!s || !s.$stable) ? !0 : r === o ? !1 : r ? !o || lr(r, o, l) : !!o;
	return !1;
}
function lr(e, t, n) {
	let r = Object.keys(t);
	if (r.length !== Object.keys(e).length) return !0;
	for (let i = 0; i < r.length; i++) {
		let a = r[i];
		if (ur(t, e, a) && !ir(n, a)) return !0;
	}
	return !1;
}
function ur(e, t, n) {
	let r = e[n], i = t[n];
	return n === "style" && v(r) && v(i) ? !fe(r, i) : r !== i;
}
function dr({ vnode: e, parent: t, suspense: n }, r) {
	for (; t;) {
		let n = t.subTree;
		if (n.suspense && n.suspense.activeBranch === e && (n.suspense.vnode.el = n.el = r, e = n), n === e) (e = t.vnode).el = r, t = t.parent;
		else break;
	}
	n && n.activeBranch === e && (n.vnode.el = r);
}
var fr = {}, pr = () => Object.create(fr), mr = (e) => Object.getPrototypeOf(e) === fr;
function hr(e, t, n, r = !1) {
	let i = {}, a = pr();
	e.propsDefaults = /* @__PURE__ */ Object.create(null), _r(e, t, i, a);
	for (let t in e.propsOptions[0]) t in i || (i[t] = void 0);
	e.props = n ? r ? i : /* @__PURE__ */ Tt(i) : e.type.props ? i : a, e.attrs = a;
}
function gr(e, t, n, r) {
	let { props: i, attrs: a, vnode: { patchFlag: o } } = e, s = /* @__PURE__ */ W(i), [c] = e.propsOptions, l = !1;
	if ((r || o > 0) && !(o & 16)) {
		if (o & 8) {
			let n = e.vnode.dynamicProps;
			for (let r = 0; r < n.length; r++) {
				let o = n[r];
				if (ir(e.emitsOptions, o)) continue;
				let d = t[o];
				if (c) {
					if (u(a, o)) d !== a[o] && (a[o] = d, l = !0);
					else {
						let t = E(o);
						i[t] = vr(c, s, t, d, e, !1);
					}
				} else d !== a[o] && (a[o] = d, l = !0);
			}
		}
	} else {
		_r(e, t, i, a) && (l = !0);
		let r;
		for (let a in s) t && (u(t, a) || (r = D(a)) !== a && u(t, r)) || (c ? n && (n[a] !== void 0 || n[r] !== void 0) && (i[a] = vr(c, s, a, void 0, e, !0)) : delete i[a]);
		if (a !== s) for (let e in a) t && u(t, e) || (delete a[e], l = !0);
	}
	l && We(e.attrs, "set", "");
}
function _r(e, n, r, i) {
	let [a, o] = e.propsOptions, s = !1, c;
	if (n) for (let t in n) {
		if (ee(t)) continue;
		let l = n[t], d;
		a && u(a, d = E(t)) ? !o || !o.includes(d) ? r[d] = l : (c ||= {})[d] = l : ir(e.emitsOptions, t) || t in i && l === i[t] || (i[t] = l, s = !0);
	}
	if (o) {
		let n = /* @__PURE__ */ W(r), i = c || t;
		for (let t = 0; t < o.length; t++) {
			let s = o[t];
			r[s] = vr(a, n, s, i[s], e, !u(i, s));
		}
	}
	return s;
}
function vr(e, t, n, r, i, a) {
	let o = e[n];
	if (o != null) {
		let e = u(o, "default");
		if (e && r === void 0) {
			let e = o.default;
			if (o.type !== Function && !o.skipFactory && h(e)) {
				let { propsDefaults: a } = i;
				if (n in a) r = a[n];
				else {
					let o = yi(i);
					r = a[n] = e.call(null, t), o();
				}
			} else r = e;
			i.ce && i.ce._setProp(n, r);
		}
		o[0] && (a && !e ? r = !1 : o[1] && (r === "" || r === D(n)) && (r = !0));
	}
	return r;
}
function yr(e, r, i = !1) {
	let a = r.propsCache, o = a.get(e);
	if (o) return o;
	let c = e.props, l = {}, f = [];
	if (!c) return v(e) && a.set(e, n), n;
	if (d(c)) for (let e = 0; e < c.length; e++) {
		let n = E(c[e]);
		br(n) && (l[n] = t);
	}
	else if (c) for (let e in c) {
		let t = E(e);
		if (br(t)) {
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
function br(e) {
	return e[0] !== "$" && !ee(e);
}
var xr = (e) => e === "_" || e === "_ctx" || e === "$stable", Sr = (e) => d(e) ? e.map(ci) : [ci(e)], Cr = (e, t, n) => {
	if (t._n) return t;
	let r = mn((...e) => Sr(t(...e)), n);
	return r._c = !1, r;
}, wr = (e, t, n) => {
	let r = e._ctx;
	for (let n in e) {
		if (xr(n)) continue;
		let i = e[n];
		if (h(i)) t[n] = Cr(n, i, r);
		else if (i != null) {
			let e = Sr(i);
			t[n] = () => e;
		}
	}
}, Tr = (e, t) => {
	let n = Sr(t);
	e.slots.default = () => n;
}, Er = (e, t, n) => {
	for (let r in t) (n || !xr(r)) && (e[r] = t[r]);
}, Dr = (e, t, n) => {
	let r = e.slots = pr();
	if (e.vnode.shapeFlag & 32) {
		let e = t._;
		e ? (Er(r, t, n), n && M(r, "_", e, !0)) : wr(t, r);
	} else t && Tr(e, t);
}, Or = (e, n, r) => {
	let { vnode: i, slots: a } = e, o = !0, s = t;
	if (i.shapeFlag & 32) {
		let e = n._;
		e ? r && e === 1 ? o = !1 : Er(a, n, r) : (o = !n.$stable, wr(n, a)), s = n;
	} else n && (Tr(e, n), s = { default: 1 });
	if (o) for (let e in a) !xr(e) && s[e] == null && delete a[e];
}, kr = Vr;
function Ar(e) {
	return jr(e);
}
function jr(e, i) {
	let a = re();
	a.__VUE__ = !0;
	let { insert: o, remove: s, patchProp: c, createElement: l, createText: u, createComment: d, setText: f, setElementText: p, parentNode: m, nextSibling: h, setScopeId: g = r, insertStaticContent: _ } = e, v = (e, t, r, i = null, a = null, o = null, s = void 0, c = null, l = !!t.dynamicChildren) => {
		if (e === t) return;
		e && !$r(e, t) && (i = L(e), se(e, a, o, !0), e = null), t.patchFlag === -2 && (l = !1, t.dynamicChildren = null), t.dynamicChildren && e && e.dynamicChildren && e.dynamicChildren.hasOnce && (t.dynamicChildren === n && (t.dynamicChildren = []), t.dynamicChildren.hasOnce = !0);
		let { type: u, ref: d, shapeFlag: f } = t;
		switch (u) {
			case Hr:
				y(e, t, r, i);
				break;
			case Ur:
				b(e, t, r, i);
				break;
			case Wr:
				e ?? x(t, r, i, s);
				break;
			case J:
				k(e, t, r, i, a, o, s, c, l);
				break;
			default: f & 1 ? w(e, t, r, i, a, o, s, c, l) : f & 6 ? A(e, t, r, i, a, o, s, c, l) : (f & 64 || f & 128) && u.process(e, t, r, i, a, o, s, c, l, pe);
		}
		d != null && a ? Rn(d, e && e.ref, o, t || e, !t) : d == null && e && e.ref != null && Rn(e.ref, null, o, e, !0);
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
		if (t.type === "svg" ? o = "svg" : t.type === "math" && (o = "mathml"), e == null) T(t, n, r, i, a, o, s, c);
		else {
			let n = e.el && e.el._isVueCE ? e.el : null;
			try {
				n && n._beginPatch(), ne(e, t, i, a, o, s, c);
			} finally {
				n && n._endPatch();
			}
		}
	}, T = (e, t, n, r, i, a, s, u) => {
		let d, f, { props: m, shapeFlag: h, transition: g, dirs: _ } = e;
		if (d = e.el = l(e.type, a, m && m.is, m), h & 8 ? p(d, e.children) : h & 16 && E(e.children, d, null, r, i, Mr(e, a), s, u), _ && hn(e, null, r, "created"), te(d, e, e.scopeId, s, r), m) {
			for (let e in m) e !== "value" && !ee(e) && c(d, e, null, m[e], a, r);
			"value" in m && c(d, "value", null, m.value, a), (f = m.onVnodeBeforeMount) && fi(f, r, e);
		}
		_ && hn(e, null, r, "beforeMount");
		let v = Pr(i, g);
		v && g.beforeEnter(d), o(d, t, n), ((f = m && m.onVnodeMounted) || v || _) && kr(() => {
			try {
				f && fi(f, r, e), v && g.enter(d), _ && hn(e, null, r, "mounted");
			} finally {}
		}, i);
	}, te = (e, t, n, r, i) => {
		if (n && g(e, n), r) for (let t = 0; t < r.length; t++) g(e, r[t]);
		if (i) {
			let n = i.subTree;
			if (t === n || Br(n.type) && (n.ssContent === t || n.ssFallback === t)) {
				let t = i.vnode;
				te(e, t, t.scopeId, t.slotScopeIds, i.parent);
			}
		}
	}, E = (e, t, n, r, i, a, o, s, c = 0) => {
		for (let l = c; l < e.length; l++) {
			let c = e[l] = s ? li(e[l]) : ci(e[l]);
			v(null, c, t, n, r, i, a, o, s);
		}
	}, ne = (e, n, r, i, a, o, s) => {
		let l = n.el = e.el, { patchFlag: u, dynamicChildren: d, dirs: f } = n;
		u |= e.patchFlag & 16;
		let m = e.props || t, h = n.props || t, g;
		if (r && Nr(r, !1), (g = h.onVnodeBeforeUpdate) && fi(g, r, n, e), f && hn(n, e, r, "beforeUpdate"), r && Nr(r, !0), d && (!e.dynamicChildren || e.dynamicChildren.length !== d.length) && (u = 0, s = !1, d = null), (m.innerHTML && h.innerHTML == null || m.textContent && h.textContent == null) && p(l, ""), d ? D(e.dynamicChildren, d, l, r, i, Mr(n, a), o) : s || F(e, n, l, null, r, i, Mr(n, a), o, !1), u > 0) {
			if (u & 16) O(l, m, h, r, a);
			else if (u & 2 && m.class !== h.class && c(l, "class", null, h.class, a), u & 4 && c(l, "style", m.style, h.style, a), u & 8) {
				let e = n.dynamicProps;
				for (let t = 0; t < e.length; t++) {
					let n = e[t], i = m[n], o = h[n];
					(o !== i || n === "value") && c(l, n, i, o, a, r);
				}
			}
			u & 1 && e.children !== n.children && p(l, n.children);
		} else !s && d == null && O(l, m, h, r, a);
		((g = h.onVnodeUpdated) || f) && kr(() => {
			g && fi(g, r, n, e), f && hn(n, e, r, "updated");
		}, i);
	}, D = (e, t, n, r, i, a, o) => {
		for (let s = 0; s < t.length; s++) {
			let c = e[s], l = t[s], u = c.el && (c.type === J || !$r(c, l) || c.shapeFlag & 198) ? m(c.el) : n;
			v(c, l, u, null, r, i, a, o, !0);
		}
	}, O = (e, n, r, i, a) => {
		if (n !== r) {
			if (n !== t) for (let t in n) !ee(t) && !(t in r) && c(e, t, n[t], null, a, i);
			for (let t in r) {
				if (ee(t)) continue;
				let o = r[t], s = n[t];
				o !== s && t !== "value" && c(e, t, s, o, a, i);
			}
			"value" in r && c(e, "value", n.value, r.value, a);
		}
	}, k = (e, t, n, r, i, a, s, c, l) => {
		let d = t.el = e ? e.el : u(""), f = t.anchor = e ? e.anchor : u(""), { patchFlag: p, dynamicChildren: m, slotScopeIds: h } = t;
		h && (c = c ? c.concat(h) : h), e == null ? (o(d, n, r), o(f, n, r), E(t.children || [], n, f, i, a, s, c, l)) : p > 0 && p & 64 && m && e.dynamicChildren && e.dynamicChildren.length === m.length ? (D(e.dynamicChildren, m, n, i, a, s, c), (t.key != null || i && t === i.subTree) && Fr(e, t, !0)) : F(e, t, n, f, i, a, s, c, l);
	}, A = (e, t, n, r, i, a, o, s, c) => {
		t.slotScopeIds = s, e == null ? t.shapeFlag & 512 ? i.ctx.activate(t, n, r, o, c) : M(t, n, r, i, a, o, c) : N(e, t, c);
	}, M = (e, t, n, r, i, a, o) => {
		let s = e.component = hi(e, r, i);
		if (Vn(e) && (s.ctx.renderer = pe), Ci(s, !1, o), s.asyncDep) {
			if (i && i.registerDep(s, P, o), !e.el) {
				let r = s.subTree = ni(Ur);
				b(null, r, t, n), e.placeholder = r.el;
			}
		} else P(s, e, t, n, i, a, o);
	}, N = (e, t, n) => {
		let r = t.component = e.component;
		if (cr(e, t, n)) {
			if (r.asyncDep && !r.asyncResolved) {
				t.el = e.el, ie(r, t, n);
				return;
			}
			r.next = t, r.update();
		} else t.el = e.el, r.vnode = t;
	}, P = (e, t, n, r, i, a, o) => {
		let s = () => {
			if (e.isMounted) {
				let { next: t, bu: n, u: r, parent: s, vnode: c } = e;
				{
					let n = Lr(e);
					if (n) {
						t && (t.el = c.el, ie(e, t, o)), n.asyncDep.then(() => {
							kr(() => {
								e.isUnmounted || l();
							}, i);
						});
						return;
					}
				}
				let u = t, d;
				Nr(e, !1), t ? (t.el = c.el, ie(e, t, o)) : t = c, n && j(n), (d = t.props && t.props.onVnodeBeforeUpdate) && fi(d, s, t, c), Nr(e, !0);
				let f = ar(e), p = e.subTree;
				e.subTree = f, v(p, f, m(p.el), L(p), e, i, a), t.el = f.el, u === null && dr(e, f.el), r && kr(r, i), (d = t.props && t.props.onVnodeUpdated) && kr(() => fi(d, s, t, c), i);
			} else {
				let o, { el: s, props: c } = t, { bm: l, m: u, parent: d, root: f, type: p } = e, m = Bn(t);
				if (Nr(e, !1), l && j(l), !m && (o = c && c.onVnodeBeforeMount) && fi(o, d, t), Nr(e, !0), s && z) {
					let t = () => {
						e.subTree = ar(e), z(s, e.subTree, e, i, null);
					};
					m && p.__asyncHydrate ? p.__asyncHydrate(s, e, t) : t();
				} else {
					f.ce && f.ce._hasShadowRoot() && f.ce._injectChildStyle(p, e.parent ? e.parent.type : void 0);
					let o = e.subTree = ar(e);
					v(null, o, n, r, e, i, a), t.el = o.el;
				}
				if (u && kr(u, i), !m && (o = c && c.onVnodeMounted)) {
					let e = t;
					kr(() => fi(o, d, e), i);
				}
				(t.shapeFlag & 256 || d && Bn(d.vnode) && d.vnode.shapeFlag & 256) && e.a && kr(e.a, i), e.isMounted = !0, t = n = r = null;
			}
		};
		e.scope.on();
		let c = e.effect = new be(s);
		e.scope.off();
		let l = e.update = c.run.bind(c), u = e.job = c.runIfDirty.bind(c);
		u.i = e, u.id = e.uid, c.scheduler = () => rn(u), Nr(e, !0), l();
	}, ie = (e, t, n) => {
		t.component = e;
		let r = e.vnode.props;
		e.vnode = t, e.next = null, gr(e, t.props, r, n), Or(e, t.children, n), Me(), sn(e), Ne();
	}, F = (e, t, n, r, i, a, o, s, c = !1) => {
		let l = e && e.children, u = e ? e.shapeFlag : 0, d = t.children, { patchFlag: f, shapeFlag: m } = t;
		if (f > 0) {
			if (f & 128) {
				ae(l, d, n, r, i, a, o, s, c);
				return;
			}
			if (f & 256) {
				I(l, d, n, r, i, a, o, s, c);
				return;
			}
		}
		m & 8 ? (u & 16 && de(l, i, a), d !== l && p(n, d)) : u & 16 ? m & 16 ? ae(l, d, n, r, i, a, o, s, c) : de(l, i, a, !0) : (u & 8 && p(n, ""), m & 16 && E(d, n, r, i, a, o, s, c));
	}, I = (e, t, r, i, a, o, s, c, l) => {
		e ||= n, t ||= n;
		let u = e.length, d = t.length, f = Math.min(u, d), p = 0;
		for (; p < f; p++) {
			let n = t[p] = l ? li(t[p]) : ci(t[p]);
			v(e[p], n, r, null, a, o, s, c, l);
		}
		u > d ? de(e, a, o, !0, !1, f) : E(t, r, i, a, o, s, c, l, f);
	}, ae = (e, t, r, i, a, o, s, c, l) => {
		let u = 0, d = t.length, f = e.length - 1, p = d - 1;
		for (; u <= f && u <= p;) {
			let n = e[u], i = t[u] = l ? li(t[u]) : ci(t[u]);
			if ($r(n, i)) v(n, i, r, null, a, o, s, c, l);
			else break;
			u++;
		}
		for (; u <= f && u <= p;) {
			let n = e[f], i = t[p] = l ? li(t[p]) : ci(t[p]);
			if ($r(n, i)) v(n, i, r, null, a, o, s, c, l);
			else break;
			f--, p--;
		}
		if (u > f) {
			if (u <= p) {
				let e = p + 1, n = e < d ? t[e].el : i;
				for (; u <= p;) v(null, t[u] = l ? li(t[u]) : ci(t[u]), r, n, a, o, s, c, l), u++;
			}
		} else if (u > p) for (; u <= f;) se(e[u], a, o, !0), u++;
		else {
			let m = u, h = u, g = /* @__PURE__ */ new Map();
			for (u = h; u <= p; u++) {
				let e = t[u] = l ? li(t[u]) : ci(t[u]);
				e.key != null && g.set(e.key, u);
			}
			let _, y = 0, b = p - h + 1, x = !1, S = 0, C = Array(b);
			for (u = 0; u < b; u++) C[u] = 0;
			for (u = m; u <= f; u++) {
				let n = e[u];
				if (y >= b) {
					se(n, a, o, !0);
					continue;
				}
				let i;
				if (n.key != null) i = g.get(n.key);
				else for (_ = h; _ <= p; _++) if (C[_ - h] === 0 && $r(n, t[_])) {
					i = _;
					break;
				}
				i === void 0 ? se(n, a, o, !0) : (C[i - h] = u + 1, i >= S ? S = i : x = !0, v(n, t[i], r, null, a, o, s, c, l), y++);
			}
			let w = x ? Ir(C) : n;
			for (_ = w.length - 1, u = b - 1; u >= 0; u--) {
				let e = h + u, n = t[e], f = t[e + 1], p = e + 1 < d ? f.el || zr(f) : i;
				C[u] === 0 ? v(null, n, r, p, a, o, s, c, l) : x && (_ < 0 || u !== w[_] ? oe(n, r, p, 2) : _--);
			}
		}
	}, oe = (e, t, n, r, i = null) => {
		let { el: a, type: c, transition: l, children: u, shapeFlag: d } = e;
		if (d & 6) oe(e.component.subTree, t, n, r);
		else if (d & 128) e.suspense.move(t, n, r);
		else if (d & 64) c.move(e, t, n, pe);
		else if (c === J) {
			o(a, t, n);
			for (let e = 0; e < u.length; e++) oe(u[e], t, n, r);
			o(e.anchor, t, n);
		} else if (c === Wr) S(e, t, n);
		else if (r !== 2 && d & 1 && l) {
			if (r === 0) l.persisted && !a[An] ? o(a, t, n) : (l.beforeEnter(a), o(a, t, n), kr(() => l.enter(a), i));
			else {
				let { leave: r, delayLeave: i, afterLeave: c } = l, u = () => {
					e.ctx.isUnmounted ? s(a) : o(a, t, n);
				}, d = () => {
					let e = a._isLeaving || !!a[An];
					a._isLeaving && a[An](!0), l.persisted && !e ? u() : r(a, () => {
						u(), c && c();
					});
				};
				i ? i(a, u, d) : d();
			}
		} else o(a, t, n);
	}, se = (e, t, n, r = !1, i = !1) => {
		let { type: a, props: o, ref: s, children: c, dynamicChildren: l, shapeFlag: u, patchFlag: d, dirs: f, cacheIndex: p, memo: m } = e;
		if ((d === -2 || l && l.hasOnce) && (i = !1), s != null && (Me(), Rn(s, null, n, e, !0), Ne()), p == null || e.ctx && e.ctx !== t || (t.renderCache[p] = void 0), u & 256) {
			t.ctx.deactivate(e);
			return;
		}
		let h = u & 1 && f, g = !Bn(e), _;
		if (g && (_ = o && o.onVnodeBeforeUnmount) && fi(_, t, e), u & 6) ue(e.component, n, r);
		else {
			if (u & 128) {
				e.suspense.unmount(n, r);
				return;
			}
			h && hn(e, null, t, "beforeUnmount"), u & 64 ? e.type.remove(e, t, n, pe, r) : l && !l.hasOnce && (a !== J || d > 0 && d & 64) ? de(l, t, n, !1, !0) : (a === J && d & 384 || !i && u & 16) && de(c, t, n), r && ce(e);
		}
		let v = m != null && p == null;
		(g && (_ = o && o.onVnodeUnmounted) || h || v) && kr(() => {
			_ && fi(_, t, e), h && hn(e, null, t, "unmounted"), v && (e.el = null);
		}, n);
	}, ce = (e) => {
		let { type: t, el: n, anchor: r, transition: i } = e;
		if (t === J) {
			le(n, r);
			return;
		}
		if (t === Wr) {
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
	}, le = (e, t) => {
		let n;
		for (; e !== t;) n = h(e), s(e), e = n;
		s(t);
	}, ue = (e, t, n) => {
		let { bum: r, scope: i, job: a, subTree: o, um: s, m: c, a: l } = e;
		Rr(c), Rr(l), r && j(r), i.stop(), a ? (a.flags |= 8, se(o, e, t, n)) : e.vnode.el && o && (o.transition = e.vnode.transition, se(o, e, t, n)), s && kr(s, t), kr(() => {
			e.isUnmounted = !0;
		}, t);
	}, de = (e, t, n, r = !1, i = !1, a = 0) => {
		for (let o = a; o < e.length; o++) se(e[o], t, n, r, i);
	}, L = (e) => {
		if (e.shapeFlag & 6) return L(e.component.subTree);
		if (e.shapeFlag & 128) return e.suspense.next();
		let t = h(e.anchor || e.el), n = t && t[_n];
		return n ? h(n) : t;
	}, R = !1, fe = (e, t, n) => {
		let r;
		e == null ? t._vnode && (se(t._vnode, null, null, !0), r = t._vnode.component) : v(t._vnode || null, e, t, null, null, null, n), t._vnode = e, R ||= (R = !0, sn(r), cn(), !1);
	}, pe = {
		p: v,
		um: se,
		m: oe,
		r: ce,
		mt: M,
		mc: E,
		pc: F,
		pbc: D,
		n: L,
		o: e
	}, me, z;
	return i && ([me, z] = i(pe)), {
		render: fe,
		hydrate: me,
		createApp: $n(fe, me)
	};
}
function Mr({ type: e, props: t }, n) {
	return n === "svg" && e === "foreignObject" || n === "mathml" && e === "annotation-xml" && t && t.encoding && t.encoding.includes("html") ? void 0 : n;
}
function Nr({ effect: e, job: t }, n) {
	n ? (e.flags |= 32, t.flags |= 4) : (e.flags &= -33, t.flags &= -5);
}
function Pr(e, t) {
	return (!e || e && !e.pendingBranch) && t && !t.persisted;
}
function Fr(e, t, n = !1) {
	let r = e.children, i = t.children;
	if (d(r) && d(i)) for (let e = 0; e < r.length; e++) {
		let t = r[e], a = i[e];
		a.shapeFlag & 1 && !a.dynamicChildren && ((a.patchFlag <= 0 || a.patchFlag === 32) && (a = i[e] = li(i[e]), a.el = t.el), !n && a.patchFlag !== -2 && Fr(t, a)), a.type === Hr && (a.patchFlag === -1 && (a = i[e] = li(a)), a.el = t.el), a.type === Ur && !a.el && (a.el = t.el);
	}
}
function Ir(e) {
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
function Lr(e) {
	let t = e.subTree.component;
	if (t) return t.asyncDep && !t.asyncResolved ? t : Lr(t);
}
function Rr(e) {
	if (e) for (let t = 0; t < e.length; t++) e[t].flags |= 8;
}
function zr(e) {
	if (e.placeholder) return e.placeholder;
	let t = e.component;
	return t ? zr(t.subTree) : null;
}
var Br = (e) => e.__isSuspense;
function Vr(e, t) {
	t && t.pendingBranch ? d(e) ? t.effects.push(...e) : t.effects.push(e) : on(e);
}
var J = /* @__PURE__ */ Symbol.for("v-fgt"), Hr = /* @__PURE__ */ Symbol.for("v-txt"), Ur = /* @__PURE__ */ Symbol.for("v-cmt"), Wr = /* @__PURE__ */ Symbol.for("v-stc"), Gr = [], Kr = null;
function Y(e = !1) {
	Gr.push(Kr = e ? null : []);
}
function qr() {
	Gr.pop(), Kr = Gr[Gr.length - 1] || null;
}
var Jr = 1;
function Yr(e, t = !1) {
	Jr += e, e < 0 && Kr && t && (Kr.hasOnce = !0);
}
function Xr(e) {
	return e.dynamicChildren = Jr > 0 ? Kr || n : null, qr(), Jr > 0 && Kr && Kr.push(e), e;
}
function X(e, t, n, r, i, a) {
	return Xr(Z(e, t, n, r, i, a, !0));
}
function Zr(e, t, n, r, i) {
	return Xr(ni(e, t, n, r, i, !0));
}
function Qr(e) {
	return e ? e.__v_isVNode === !0 : !1;
}
function $r(e, t) {
	return e.type === t.type && e.key === t.key;
}
var ei = ({ key: e }) => e ?? null, ti = ({ ref: e, ref_key: t, ref_for: n }) => (typeof e == "number" && (e = "" + e), e == null ? null : g(e) || /* @__PURE__ */ Ft(e) || h(e) ? {
	i: dn,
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
		key: t && ei(t),
		ref: t && ti(t),
		scopeId: fn,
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
		ctx: dn
	};
	return s ? (ui(c, n), a & 128 && e.normalize(c)) : n && (c.shapeFlag |= g(n) ? 8 : 16), Jr > 0 && !o && Kr && (c.patchFlag > 0 || a & 6) && c.patchFlag !== 32 && Kr.push(c), c;
}
var ni = ri;
function ri(e, t = null, n = null, r = 0, i = null, a = !1) {
	if (e && e !== Kn || (e = Ur), Qr(e)) {
		let r = ai(e, t, !0);
		return n && ui(r, n), Jr > 0 && !a && Kr && (r.shapeFlag & 6 ? Kr[Kr.indexOf(e)] = r : Kr.push(r)), r.patchFlag = -2, r;
	}
	if (Ai(e) && (e = e.__vccOpts), t) {
		t = ii(t);
		let { class: e, style: n } = t;
		e && !g(e) && (t.class = se(e)), v(n) && (/* @__PURE__ */ jt(n) && !d(n) && (n = s({}, n)), t.style = ie(n));
	}
	let o = g(e) ? 1 : Br(e) ? 128 : vn(e) ? 64 : v(e) ? 4 : h(e) ? 2 : 0;
	return Z(e, t, n, r, i, o, a, !0);
}
function ii(e) {
	return e ? /* @__PURE__ */ jt(e) || mr(e) ? s({}, e) : e : null;
}
function ai(e, t, n = !1, r = !1) {
	let { props: i, ref: a, patchFlag: o, children: s, transition: c } = e, l = t ? di(i || {}, t) : i, u = {
		__v_isVNode: !0,
		__v_skip: !0,
		type: e.type,
		props: l,
		key: l && ei(l),
		ref: t && t.ref ? n && a ? d(a) ? a.concat(ti(t)) : [a, ti(t)] : ti(t) : a,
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
		ssContent: e.ssContent && ai(e.ssContent),
		ssFallback: e.ssFallback && ai(e.ssFallback),
		placeholder: e.placeholder,
		el: e.el,
		anchor: e.anchor,
		ctx: e.ctx,
		ce: e.ce,
		cacheIndex: e.cacheIndex
	};
	return c && r && Nn(u, c.clone(u)), u;
}
function oi(e = " ", t = 0) {
	return ni(Hr, null, e, t);
}
function si(e, t) {
	let n = ni(Wr, null, e);
	return n.staticCount = t, n;
}
function Q(e = "", t = !1) {
	return t ? (Y(), Zr(Ur, null, e)) : ni(Ur, null, e);
}
function ci(e) {
	return e == null || typeof e == "boolean" ? ni(Ur) : d(e) ? ni(J, null, e.slice()) : Qr(e) ? li(e) : ni(Hr, null, String(e));
}
function li(e) {
	return e.el === null && e.patchFlag !== -1 || e.memo ? e : ai(e);
}
function ui(e, t) {
	let n = 0, { shapeFlag: r } = e;
	if (t == null) t = null;
	else if (d(t)) n = 16;
	else if (typeof t == "object") {
		if (r & 65) {
			let n = t.default;
			n && (n._c && (n._d = !1), ui(e, n()), n._c && (n._d = !0));
			return;
		}
		{
			n = 32;
			let r = t._;
			!r && !mr(t) ? t._ctx = dn : r === 3 && dn && (dn.slots._ === 1 ? t._ = 1 : (t._ = 2, e.patchFlag |= 1024));
		}
	} else if (h(t)) {
		if (r & 65) {
			ui(e, { default: t });
			return;
		}
		t = {
			default: t,
			_ctx: dn
		}, n = 32;
	} else t = String(t), r & 64 ? (n = 16, t = [oi(t)]) : n = 8;
	e.children = t, e.shapeFlag |= n;
}
function di(...e) {
	let t = {};
	for (let n = 0; n < e.length; n++) {
		let r = e[n];
		for (let e in r) if (e === "class") t.class !== r.class && (t.class = se([t.class, r.class]));
		else if (e === "style") t.style = ie([t.style, r.style]);
		else if (a(e)) {
			let n = t[e], i = r[e];
			i && n !== i && !(d(n) && n.includes(i)) ? t[e] = n ? [].concat(n, i) : i : i == null && n == null && !o(e) && (t[e] = i);
		} else e !== "" && (t[e] = r[e]);
	}
	return t;
}
function fi(e, t, n, r = null) {
	Gt(e, t, 7, [n, r]);
}
var pi = Zn(), mi = 0;
function hi(e, n, r) {
	let i = e.type, a = (n ? n.appContext : e.appContext) || pi, o = {
		uid: mi++,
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
		scope: new ve(!0),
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
		propsOptions: yr(i, a),
		emitsOptions: rr(i, a),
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
	return o.ctx = { _: o }, o.root = n ? n.root : o, o.emit = nr.bind(null, o), e.ce && e.ce(o), o;
}
var gi = null, _i, vi;
{
	let e = re(), t = (t, n) => {
		let r;
		return (r = e[t]) || (r = e[t] = []), r.push(n), (e) => {
			r.length > 1 ? r.forEach((t) => t(e)) : r[0](e);
		};
	};
	_i = t("__VUE_INSTANCE_SETTERS__", (e) => gi = e), vi = t("__VUE_SSR_SETTERS__", (e) => Si = e);
}
var yi = (e) => {
	let t = gi;
	return _i(e), e.scope.on(), () => {
		e.scope.off(), _i(t);
	};
}, bi = () => {
	gi && gi.scope.off(), _i(null);
};
function xi(e) {
	return e.vnode.shapeFlag & 4;
}
var Si = !1;
function Ci(e, t = !1, n = !1) {
	t && vi(t);
	let { props: r, children: i } = e.vnode, a = xi(e);
	hr(e, r, a, t), Dr(e, i, n || t);
	let o = a ? wi(e, t) : void 0;
	return t && vi(!1), o;
}
function wi(e, t) {
	let n = e.type;
	e.accessCache = /* @__PURE__ */ Object.create(null), e.proxy = new Proxy(e.ctx, Xn);
	let { setup: r } = n;
	if (r) {
		Me();
		let n = e.setupContext = r.length > 1 ? Oi(e) : null, i = yi(e), a = Wt(r, e, 0, [e.props, n]), o = y(a);
		if (Ne(), i(), (o || e.sp) && !Bn(e) && Fn(e), o) {
			if (a.then(bi, bi), t) return a.then((n) => {
				vi(!0);
				try {
					Ti(e, n, t);
				} finally {
					vi(!1);
				}
			}).catch((t) => {
				Kt(t, e, 0);
			});
			e.asyncDep = a;
		} else Ti(e, a, t);
	} else Ei(e, t);
}
function Ti(e, t, n) {
	h(t) ? e.type.__ssrInlineRender ? e.ssrRender = t : e.render = t : v(t) && (e.setupState = Bt(t)), Ei(e, n);
}
function Ei(e, t, n) {
	let i = e.type;
	e.render ||= i.render || r;
}
var Di = { get(e, t) {
	return Ue(e, "get", ""), e[t];
} };
function Oi(e) {
	return {
		attrs: new Proxy(e.attrs, Di),
		slots: e.slots,
		emit: e.emit,
		expose: (t) => {
			e.exposed = t || {};
		}
	};
}
function ki(e) {
	return e.exposed ? e.exposeProxy ||= new Proxy(Bt(Mt(e.exposed)), {
		get(t, n) {
			if (n in t) return t[n];
			if (n in Jn) return Jn[n](e);
		},
		has(e, t) {
			return t in e || t in Jn;
		}
	}) : e.proxy;
}
function Ai(e) {
	return h(e) && "__vccOpts" in e;
}
var ji = (e, t) => /* @__PURE__ */ Ht(e, t, Si), Mi = "3.5.43", Ni = void 0, Pi = typeof window < "u" && window.trustedTypes;
if (Pi) try {
	Ni = /* @__PURE__ */ Pi.createPolicy("vue", { createHTML: (e) => e });
} catch {}
var Fi = Ni ? (e) => Ni.createHTML(e) : (e) => e, Ii = "http://www.w3.org/2000/svg", Li = "http://www.w3.org/1998/Math/MathML", Ri = typeof document < "u" ? document : null, zi = Ri && /* @__PURE__ */ Ri.createElement("template"), Bi = {
	insert: (e, t, n) => {
		t.insertBefore(e, n || null);
	},
	remove: (e) => {
		let t = e.parentNode;
		t && t.removeChild(e);
	},
	createElement: (e, t, n, r) => {
		let i = t === "svg" ? Ri.createElementNS(Ii, e) : t === "mathml" ? Ri.createElementNS(Li, e) : n ? Ri.createElement(e, { is: n }) : Ri.createElement(e);
		return e === "select" && r && r.multiple != null && i.setAttribute("multiple", r.multiple), i;
	},
	createText: (e) => Ri.createTextNode(e),
	createComment: (e) => Ri.createComment(e),
	setText: (e, t) => {
		e.nodeValue = t;
	},
	setElementText: (e, t) => {
		e.textContent = t;
	},
	parentNode: (e) => e.parentNode,
	nextSibling: (e) => e.nextSibling,
	querySelector: (e) => Ri.querySelector(e),
	setScopeId(e, t) {
		e.setAttribute(t, "");
	},
	insertStaticContent(e, t, n, r, i, a) {
		let o = n ? n.previousSibling : t.lastChild;
		if (i && (i === a || i.nextSibling)) for (; t.insertBefore(i.cloneNode(!0), n), i !== a && (i = i.nextSibling););
		else {
			zi.innerHTML = Fi(r === "svg" ? `<svg>${e}</svg>` : r === "mathml" ? `<math>${e}</math>` : e);
			let i = zi.content;
			if (r === "svg" || r === "mathml") {
				let e = i.firstChild;
				for (; e.firstChild;) i.appendChild(e.firstChild);
				i.removeChild(e);
			}
			t.insertBefore(i, n);
		}
		return [o ? o.nextSibling : t.firstChild, n ? n.previousSibling : t.lastChild];
	}
}, Vi = /* @__PURE__ */ Symbol("_vtc");
function Hi(e, t, n) {
	let r = e[Vi];
	r && (t = (t ? [t, ...r] : [...r]).join(" ")), t == null ? e.removeAttribute("class") : n ? e.setAttribute("class", t) : e.className = t;
}
var Ui = /* @__PURE__ */ Symbol("_vod"), Wi = /* @__PURE__ */ Symbol("_vsh"), Gi = /* @__PURE__ */ Symbol(""), Ki = /(?:^|;)\s*display\s*:/;
function qi(e, t, n) {
	let r = e.style, i = g(n), a = !1;
	if (n && !i) {
		if (t) {
			if (g(t)) for (let e of t.split(";")) {
				let t = e.slice(0, e.indexOf(":")).trim();
				n[t] ?? Yi(r, t, "");
			}
			else for (let e in t) n[e] ?? Yi(r, e, "");
		}
		for (let i in n) {
			i === "display" && (a = !0);
			let o = n[i];
			o == null ? Yi(r, i, "") : $i(e, i, !g(t) && t ? t[i] : void 0, o) || Yi(r, i, o);
		}
	} else if (i) {
		if (t !== n) {
			let e = r[Gi];
			e && (n += ";" + e), r.cssText = n, a = Ki.test(n);
		}
	} else t && e.removeAttribute("style");
	Ui in e && (e[Ui] = a ? r.display : "", e[Wi] && (r.display = "none"));
}
var Ji = /\s*!important$/;
function Yi(e, t, n) {
	if (d(n)) n.forEach((n) => Yi(e, t, n));
	else if (n ??= "", t.startsWith("--")) Ji.test(n) ? e.setProperty(t, n.replace(Ji, ""), "important") : e.setProperty(t, n);
	else {
		let r = Qi(e, t);
		Ji.test(n) ? e.setProperty(D(r), n.replace(Ji, ""), "important") : e[r] = n;
	}
}
var Xi = [
	"Webkit",
	"Moz",
	"ms"
], Zi = {};
function Qi(e, t) {
	let n = Zi[t];
	if (n) return n;
	let r = E(t);
	if (r !== "filter" && r in e) return Zi[t] = r;
	r = O(r);
	for (let n = 0; n < Xi.length; n++) {
		let i = Xi[n] + r;
		if (i in e) return Zi[t] = i;
	}
	return t;
}
function $i(e, t, n, r) {
	return e.tagName === "TEXTAREA" && (t === "width" || t === "height") && g(r) && n === r;
}
var ea = "http://www.w3.org/1999/xlink";
function ta(e, t, n, r, i, a = ce(t)) {
	r && t.startsWith("xlink:") ? n == null ? e.removeAttributeNS(ea, t.slice(6, t.length)) : e.setAttributeNS(ea, t, n) : n == null || a && !le(n) ? e.removeAttribute(t) : e.setAttribute(t, a ? "" : _(n) ? String(n) : n);
}
function na(e, t, n, r, i) {
	if (t === "innerHTML" || t === "textContent") {
		n != null && (e[t] = t === "innerHTML" ? Fi(n) : n);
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
		r === "boolean" ? n = le(n) : n == null && r === "string" ? (n = "", o = !0) : r === "number" && (n = 0, o = !0);
	}
	try {
		e[t] = n;
	} catch {}
	o && e.removeAttribute(i || t);
}
function ra(e, t, n, r) {
	e.addEventListener(t, n, r);
}
function ia(e, t, n, r) {
	e.removeEventListener(t, n, r);
}
var aa = /* @__PURE__ */ Symbol("_vei");
function oa(e, t, n, r, i = null) {
	let a = e[aa] || (e[aa] = {}), o = a[t];
	if (r && o) o.value = r;
	else {
		let [n, s] = la(t);
		r ? ra(e, n, a[t] = pa(r, i), s) : o && (ia(e, n, o, s), a[t] = void 0);
	}
}
var sa = /(Once|Passive|Capture)$/, ca = /^on:?(?:Once|Passive|Capture)$/;
function la(e) {
	let t, n;
	for (; (n = e.match(sa)) && !ca.test(e);) t ||= {}, e = e.slice(0, e.length - n[1].length), t[n[1].toLowerCase()] = !0;
	return [e[2] === ":" ? e.slice(3) : D(e.slice(2)), t];
}
var ua = 0, da = /* @__PURE__ */ Promise.resolve(), fa = () => ua ||= (da.then(() => ua = 0), Date.now());
function pa(e, t) {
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
				e && Gt(e, t, 5, a);
			}
		} else Gt(r, t, 5, [e]);
	};
	return n.value = e, n.attached = fa(), n;
}
var ma = (e) => e.charCodeAt(0) === 111 && e.charCodeAt(1) === 110 && e.charCodeAt(2) > 96 && e.charCodeAt(2) < 123, ha = (e, t, n, r, i, s) => {
	let c = i === "svg";
	t === "class" ? Hi(e, r, c) : t === "style" ? qi(e, n, r) : a(t) ? o(t) || oa(e, t, n, r, s) : (t[0] === "." ? (t = t.slice(1), 1) : t[0] === "^" ? (t = t.slice(1), 0) : ga(e, t, r, c)) ? (na(e, t, r), e.tagName.includes("-") || t !== "value" && t !== "checked" && t !== "selected" || ta(e, t, r, c, s, t !== "value")) : e._isVueCE && (_a(e, t) || e._def.__asyncLoader && (/[A-Z]/.test(t) || !g(r))) ? na(e, E(t), r, s, t) : (t === "true-value" ? e._trueValue = r : t === "false-value" && (e._falseValue = r), ta(e, t, r, c));
};
function ga(e, t, n, r) {
	if (r) return !!(t === "innerHTML" || t === "textContent" || t in e && ma(t) && h(n));
	if (t === "spellcheck" || t === "draggable" || t === "translate" || t === "autocorrect" || t === "sandbox" && e.tagName === "IFRAME" || t === "form" || t === "list" && e.tagName === "INPUT" || t === "type" && e.tagName === "TEXTAREA") return !1;
	if (t === "width" || t === "height") {
		let t = e.tagName;
		if (t === "IMG" || t === "VIDEO" || t === "CANVAS" || t === "SOURCE") return !1;
	}
	return ma(t) && g(n) ? !1 : t in e;
}
function _a(e, t) {
	let n = e._def.props;
	if (!n) return !1;
	let r = E(t);
	return Array.isArray(n) ? n.some((e) => E(e) === r) : Object.keys(n).some((e) => E(e) === r);
}
var va = (e) => {
	let t = e.props["onUpdate:modelValue"] || !1;
	return d(t) ? (e) => j(t, e) : t;
};
function ya(e) {
	e.target.composing = !0;
}
function ba(e) {
	let t = e.target;
	t.composing && (t.composing = !1, t.dispatchEvent(new Event("input")));
}
var xa = /* @__PURE__ */ Symbol("_assign"), Sa = /* @__PURE__ */ Symbol("_initialValue");
function Ca(e, t, n) {
	return t && (e = e.trim()), n && (e = N(e)), e;
}
var $ = {
	created(e, { modifiers: { lazy: t, trim: n, number: r } }, i) {
		e.parentNode && (e.type === "text" ? e[Sa] = e.defaultValue.replace(/[\r\n]/g, "") : e.type === "textarea" && (e[Sa] = e.defaultValue.replace(/\r\n?/g, "\n"))), e[xa] = va(i);
		let a = r || i.props && i.props.type === "number";
		ra(e, t ? "change" : "input", (t) => {
			t.target.composing || e[xa](Ca(e.value, n, a));
		}), (n || a) && ra(e, "change", () => {
			e.value = Ca(e.value, n, a);
		}), t || (ra(e, "compositionstart", ya), ra(e, "compositionend", ba), ra(e, "change", ba));
	},
	mounted(e, { value: t, modifiers: { trim: n, number: r } }) {
		let i = t ?? "", a = e[Sa];
		delete e[Sa], a !== void 0 && (e.type === "text" || e.type === "textarea") && e.value !== a ? e[xa](Ca(e.value, n, r)) : e.value = i;
	},
	beforeUpdate(e, { value: t, oldValue: n, modifiers: { lazy: r, trim: i, number: a } }, o) {
		if (e[xa] = va(o), e.composing) return;
		let s = (a || e.type === "number") && !/^0\d/.test(e.value) ? N(e.value) : e.value, c = t ?? "";
		if (s === c) return;
		let l = e.getRootNode();
		(l instanceof Document || l instanceof ShadowRoot) && l.activeElement === e && e.type !== "range" && (r && t === n || i && e.value.trim() === c) || (e.value = c);
	}
}, wa = {
	deep: !0,
	created(e, t, n) {
		e[xa] = va(n), ra(e, "change", () => {
			let t = e._modelValue, n = ka(e), r = e.checked, i = e[xa];
			if (d(t)) {
				let e = pe(t, n), a = e !== -1;
				if (r && !a) i(t.concat(n));
				else if (!r && a) {
					let n = [...t];
					n.splice(e, 1), i(n);
				}
			} else if (p(t)) {
				let e = new Set(t);
				r ? e.add(n) : e.delete(n), i(e);
			} else i(Aa(e, r));
		});
	},
	mounted: Ta,
	beforeUpdate(e, t, n) {
		e[xa] = va(n), Ta(e, t, n);
	}
};
function Ta(e, { value: t, oldValue: n }, r) {
	e._modelValue = t;
	let i;
	if (d(t)) i = pe(t, r.props.value) > -1;
	else if (p(t)) i = t.has(r.props.value);
	else {
		if (t === n) return;
		i = fe(t, Aa(e, !0));
	}
	e.checked !== i && (e.checked = i);
}
var Ea = {
	deep: !0,
	created(e, { value: t, modifiers: { number: n } }, r) {
		e._modelValue = t, ra(e, "change", () => {
			let t = Array.prototype.filter.call(e.options, (e) => e.selected).map((e) => n ? N(ka(e)) : ka(e)), r = e.multiple, i = r ? p(e._modelValue) ? new Set(t) : t : t[0], a = e._pendingValue = [r, r ? d(i) ? t.slice() : t : i];
			try {
				e[xa](i);
			} finally {
				tn(() => {
					e._pendingValue === a && (e._pendingValue = void 0);
				});
			}
		}), e[xa] = va(r);
	},
	mounted(e, { value: t }) {
		Oa(e, t);
	},
	beforeUpdate(e, { value: t }, n) {
		e._modelValue = t, e[xa] = va(n);
	},
	updated(e, { value: t }) {
		let n = e._pendingValue;
		e._pendingValue = void 0, n && n[0] === e.multiple && Da(t, n[1], n[0]) || Oa(e, t);
	}
};
function Da(e, t, n) {
	if (!n || d(e)) return fe(e, t);
	if (p(e)) {
		if (e.size !== t.length) return !1;
		for (let n of t) if (!e.has(n)) return !1;
		return !0;
	}
	return !1;
}
function Oa(e, t) {
	let n = e.multiple, r = d(t);
	if (!n || r || p(t)) {
		for (let i = 0, a = e.options.length; i < a; i++) {
			let a = e.options[i], o = ka(a);
			if (n) {
				if (r) {
					let e = typeof o;
					a.selected = e === "string" || e === "number" ? t.some((e) => String(e) === String(o)) : pe(t, o) > -1;
				} else a.selected = t.has(o);
			} else if (fe(ka(a), t)) {
				e.selectedIndex !== i && (e.selectedIndex = i);
				return;
			}
		}
		!n && e.selectedIndex !== -1 && (e.selectedIndex = -1);
	}
}
function ka(e) {
	return "_value" in e ? e._value : e.value;
}
function Aa(e, t) {
	let n = t ? "_trueValue" : "_falseValue";
	return n in e ? e[n] : t;
}
var ja = [
	"ctrl",
	"shift",
	"alt",
	"meta"
], Ma = {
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
	exact: (e, t) => ja.some((n) => e[`${n}Key`] && !t.includes(n))
}, Na = (e, t) => {
	if (!e) return e;
	let n = e._withMods ||= {}, r = t.join(".");
	return n[r] || (n[r] = ((n, ...r) => {
		for (let e = 0; e < t.length; e++) {
			let r = Ma[t[e]];
			if (r && r(n, t)) return;
		}
		return e(n, ...r);
	}));
}, Pa = /* @__PURE__ */ s({ patchProp: ha }, Bi), Fa;
function Ia() {
	return Fa ||= Ar(Pa);
}
var La = ((...e) => {
	let t = Ia().createApp(...e), { mount: n } = t;
	return t.mount = (e) => {
		let r = za(e);
		if (!r) return;
		let i = t._component;
		h(i) || i.render || i.template || (i.template = r.innerHTML), r.nodeType === 1 && (r.textContent = "");
		let a = n(r, !1, Ra(r));
		return r instanceof Element && (r.removeAttribute("v-cloak"), r.setAttribute("data-v-app", "")), a;
	}, t;
});
function Ra(e) {
	if (e instanceof SVGElement) return "svg";
	if (typeof MathMLElement == "function" && e instanceof MathMLElement) return "mathml";
}
function za(e) {
	return g(e) ? document.querySelector(e) : e;
}
// src/AuthShell.vue?vue&type=script&setup=true&lang.ts
var Ba = ["hidden"], Va = {
	class: "setup-card",
	"aria-labelledby": "setup-form-title"
}, Ha = ["disabled"], Ua = ["hidden", "disabled"], Wa = ["hidden"], Ga = {
	class: "login-card",
	"aria-labelledby": "sign-in-title"
}, Ka = ["disabled"], qa = /* @__PURE__ */ Pn({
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
			n && (n.hidden = !0), p.value && (p.value.hidden = t !== "setup"), m.value && (m.value.hidden = t !== "login"), r && (r.hidden = t !== "app"), t === "login" && f.value && (f.value.value = "");
		}
		Wn(() => {
			window.addEventListener("gfs:auth-view", _);
		}), Gn(() => {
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
					t.value = !0, await tn(), a.value && (a.value.textContent = window.gfsAuthAPI.translate("setup.creatingButton")), window.gfsAuthAPI.status("setup", "setup.initializing");
					try {
						await window.gfsAuthAPI.bootstrap(s.value.value, c.value.value, u.value.value), v(), window.gfsAuthAPI.showLogin("setup.complete", "success");
					} catch (e) {
						window.gfsAuthAPI.conflict(e) ? (v(), window.gfsAuthAPI.showLogin("setup.alreadyComplete", "error")) : (window.gfsAuthAPI.error("setup", e), window.gfsAuthAPI.uncertain(e) && (n.value = !0, window.gfsAuthAPI.status("setup", "setup.uncertain", "error"), await tn(), await y()));
					} finally {
						for (let e of [
							c,
							l,
							u
						]) e.value && (e.value.value = "");
						t.value = !1, await tn(), a.value && (a.value.textContent = window.gfsAuthAPI.translate("setup.createButton"));
					}
				}
			}
		}
		async function x() {
			if (!i.value) {
				i.value = !0, await tn(), o.value && (o.value.textContent = window.gfsAuthAPI.translate("login.signingInButton")), window.gfsAuthAPI.status("login", "login.starting");
				try {
					await window.gfsAuthAPI.login(d.value.value, f.value.value);
				} catch (e) {
					window.gfsAuthAPI.error("login", e);
				} finally {
					f.value && (f.value.value = ""), i.value = !1, await tn(), o.value && (o.value.textContent = window.gfsAuthAPI.translate("login.button"));
				}
			}
		}
		return (e, _) => (Y(), X(J, null, [
			(Y(), Zr(Dn, { to: ".account-block" }, [Z("button", {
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
			}, [_[7] ||= si("<section class=\"setup-aside\" aria-labelledby=\"setup-title\"><div class=\"brand-lockup\"><span class=\"brand-mark\" aria-hidden=\"true\">GFS</span><span class=\"brand-name\" data-i18n=\"brand.name\">文件中转台</span></div><div class=\"setup-statement\"><p class=\"eyebrow\" data-i18n=\"setup.eyebrow\">一次性初始化</p><h1 id=\"setup-title\"><span data-i18n=\"setup.titleLine1\">创建首个</span><br><span data-i18n=\"setup.titleLine2\">管理空间</span></h1><p data-i18n=\"setup.description\">创建初始管理员账户。数据库、监听器、TLS、代理和密钥设置仍由运维人员控制。</p></div><ol class=\"setup-steps\" aria-label=\"初始化进度\" data-i18n-aria-label=\"setup.progressLabel\"><li class=\"active\"><span>01</span> <span data-i18n=\"setup.progressAdmin\">管理员</span></li><li><span>02</span> <span data-i18n=\"setup.progressLogin\">登录</span></li></ol></section>", 1), Z("section", Va, [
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
					onSubmit: Na(b, ["prevent"])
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
					}, "创建管理员", 8, Ha)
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
				}, "复查安装状态", 8, Ua)
			])], 8, Ba),
			Z("main", {
				id: "login-view",
				ref_key: "loginView",
				ref: m,
				class: "login-shell",
				hidden: h.value !== "login"
			}, [_[12] ||= si("<section class=\"login-intro\" aria-labelledby=\"login-title\"><div class=\"brand-lockup\"><span class=\"brand-mark\" aria-hidden=\"true\">GFS</span><span class=\"brand-name\" data-i18n=\"brand.name\">文件中转台</span></div><div class=\"login-statement\"><p class=\"eyebrow\" data-i18n=\"login.eyebrow\">私有文件交换</p><h1 id=\"login-title\"><span data-i18n=\"login.titleLine1\">文件流转</span><br><span data-i18n=\"login.titleLine2\">控制始终在手</span></h1><p data-i18n=\"login.description\">上传任意格式的文件，管理全部资源，并按需创建或撤销分享链接。</p></div><p class=\"system-note\"><span aria-hidden=\"true\"></span> <span data-i18n=\"login.sessionNote\">同源浏览器会话</span></p></section>", 1), Z("section", Ga, [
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
					onSubmit: Na(x, ["prevent"])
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
					}, "登录", 8, Ka)
				], 32),
				_[11] ||= Z("p", {
					id: "login-status",
					class: "status-line",
					role: "status",
					"aria-live": "polite",
					"data-i18n-runtime": "login.checking",
					"data-i18n-values": "{}"
				}, "正在检查会话...", -1)
			])], 8, Wa)
		], 64));
	}
});
// src/publications.ts
function Ja(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function Ya(e, t) {
	let n = Object.keys(e).sort(), r = [...t].sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function Xa(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function Za(e) {
	return Number.isSafeInteger(e) && Number(e) >= 0;
}
function Qa(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function $a(e, t) {
	return typeof e == "string" && e.length > 0 && [...e].length <= t && e.trim() === e && !/\p{Cc}/u.test(e);
}
function eo(e, t) {
	return typeof e == "string" && [...e].length <= t && !/\p{Cc}/u.test(e);
}
function to(e) {
	return eo(e, 1024) && e.length > 0 && e.trim() === e && !/[\\/]/.test(e) && new TextEncoder().encode(e).length <= 1024;
}
function no(e, t) {
	let n = new TextEncoder().encode(e), r = new TextEncoder().encode(t);
	for (let e = 0; e < Math.min(n.length, r.length); e++) if (n[e] !== r[e]) return n[e] - r[e];
	return n.length - r.length;
}
function ro(e) {
	let t = Ja(e), n = t?.tags;
	return !!(t && Ya(t, [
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
	]) && typeof t.public_id == "string" && /^[A-Za-z0-9_-]{43}$/.test(t.public_id) && to(t.name) && eo(t.title, 255) && eo(t.description, 4096) && Array.isArray(n) && n.length <= 100 && n.every((e, t) => $a(e, 255) && (t === 0 || no(String(n[t - 1]), e) < 0)) && (t.type === "file" || t.type === "text" || t.type === "image") && $a(t.publisher, 191) && Za(t.size_bytes) && Za(t.view_count) && Za(t.download_count) && Qa(t.published_at) && t.detail_path === `/r/${t.public_id}` && typeof t.raw_path == "string" && RegExp(`^/u/${t.public_id}/[^/?#]+$`).test(t.raw_path));
}
function io(e) {
	if (!ro(e)) throw Error("invalid publication response");
	return e;
}
function ao(e) {
	let t = Ja(e);
	if (!t || !Ya(t, ["publication"])) throw Error("invalid publication response");
	return io(t.publication);
}
function oo(e) {
	let t = Ja(e);
	if (!t || !Ya(t, [
		"publications",
		"has_more",
		"next_cursor"
	]) || !Array.isArray(t.publications) || !t.publications.every(ro) || typeof t.has_more != "boolean" || !(t.next_cursor === null || typeof t.next_cursor == "string" && t.next_cursor.length > 0 && t.next_cursor.length <= 4096) || t.has_more !== (typeof t.next_cursor == "string")) throw Error("invalid publication page response");
	return t;
}
function so(e, t) {
	let n = Ja(e);
	if (!Xa(t) || !n || !Ya(n, [
		"resource_id",
		"publication",
		"active_block"
	]) || n.resource_id !== t) throw Error("invalid publication management response");
	let r = Ja(n.publication);
	if (n.publication !== null && (!r || !Ya(r, [
		"id",
		"public_id",
		"state",
		"publisher",
		"view_count",
		"download_count",
		"published_at"
	]) || !Xa(r.id) || typeof r.public_id != "string" || !/^[A-Za-z0-9_-]{43}$/.test(r.public_id) || r.state !== "active" && r.state !== "unpublished" && r.state !== "hidden" || !$a(r.publisher, 191) || !Za(r.view_count) || !Za(r.download_count) || !Qa(r.published_at))) throw Error("invalid publication management response");
	let i = Ja(n.active_block);
	if (n.active_block !== null && (!i || !Ya(i, ["reason", "blocked_at"]) || !$a(i.reason, 1024) || !Qa(i.blocked_at)) || r && i) throw Error("invalid publication management response");
	return n;
}
function co(e) {
	for (let [t, n] of Object.entries(e)) if (!(t === "q" || t === "tag" || t === "publisher" ? $a(n, t === "publisher" ? 191 : 255) && n.isWellFormed() : t === "type" ? [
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
function lo(e) {
	return Number.isSafeInteger(e) && Number(e) >= 0;
}
function uo(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function fo(e, t) {
	let n = Object.keys(e).sort(), r = [...t].sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function po(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function mo(e) {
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
	if (!n || !r || !i.every(lo) || !a.every(lo) || !lo(t?.effective_download_bandwidth_bps) || typeof r.period_start_utc != "string" || typeof r.period_end_utc != "string") throw Error("invalid usage response");
	return t;
}
function ho(e) {
	let t = uo(e), n = uo(t?.storage), r = uo(t?.monthly_egress);
	if (!t || !fo(t, ["storage", "monthly_egress"]) || !n || !fo(n, [
		"committed_bytes",
		"reserved_bytes",
		"committed_count",
		"reserved_count"
	]) || !Object.values(n).every(lo) || !r || !fo(r, [
		"period_start_utc",
		"period_end_utc",
		"committed_bytes",
		"reserved_bytes"
	]) || !lo(r.committed_bytes) || !lo(r.reserved_bytes) || !po(r.period_start_utc) || !po(r.period_end_utc) || Date.parse(r.period_start_utc) >= Date.parse(r.period_end_utc)) throw Error("invalid admin stats response");
	return t;
}
function go(e, t, n) {
	return n === 0 ? null : Math.min(100, Math.round((e + t) / n * 100));
}
function _o(e, t) {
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
var vo = { class: "image-preview" }, yo = {
	key: 0,
	role: "status"
}, bo = ["src", "alt"], xo = /* @__PURE__ */ Pn({
	__name: "ImagePreview",
	props: {
		src: {},
		name: {},
		unavailable: {}
	},
	setup(e) {
		let t = /* @__PURE__ */ G(!1);
		return (n, r) => (Y(), X("div", vo, [t.value ? (Y(), X("p", yo, z(e.unavailable), 1)) : (Y(), X("img", {
			key: 1,
			src: e.src,
			alt: e.name,
			width: "256",
			height: "256",
			loading: "lazy",
			decoding: "async",
			referrerpolicy: "no-referrer",
			onError: r[0] ||= (e) => t.value = !0
		}, null, 40, bo))]));
	}
}), So = function(e, t) {
	let n = e, r = wo[t], i = null, a = 0, o = null, s = [], c = {}, l = function(e, t) {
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
			let r = Eo.getLostPoint(c);
			(n == 0 || e > r) && (e = r, t = n);
		}
		return t;
	}, f = function() {
		for (let e = 8; e < a - 8; e += 1) i[e][6] ?? (i[e][6] = e % 2 == 0);
		for (let e = 8; e < a - 8; e += 1) i[6][e] ?? (i[6][e] = e % 2 == 0);
	}, p = function() {
		let e = Eo.getPatternPosition(n);
		for (let t = 0; t < e.length; t += 1) for (let n = 0; n < e.length; n += 1) {
			let r = e[t], a = e[n];
			if (i[r][a] == null) for (let e = -2; e <= 2; e += 1) for (let t = -2; t <= 2; t += 1) e == -2 || e == 2 || t == -2 || t == 2 || e == 0 && t == 0 ? i[r + e][a + t] = !0 : i[r + e][a + t] = !1;
		}
	}, m = function(e) {
		let t = Eo.getBCHTypeNumber(n);
		for (let n = 0; n < 18; n += 1) {
			let r = !e && (t >> n & 1) == 1;
			i[Math.floor(n / 3)][n % 3 + a - 8 - 3] = r;
		}
		for (let n = 0; n < 18; n += 1) {
			let r = !e && (t >> n & 1) == 1;
			i[n % 3 + a - 8 - 3][Math.floor(n / 3)] = r;
		}
	}, h = function(e, t) {
		let n = r << 3 | t, o = Eo.getBCHTypeInfo(n);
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
		let n = -1, r = a - 1, o = 7, s = 0, c = Eo.getMaskFunction(t);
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
			let u = Eo.getErrorCorrectPolynomial(l), d = Oo(a[s], u.getLength() - 1).mod(u);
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
		let r = ko.getRSBlocks(e, t), i = Ao();
		for (let t = 0; t < n.length; t += 1) {
			let r = n[t];
			i.put(r.getMode(), 4), i.put(r.getLength(), Eo.getLengthInBits(r.getMode(), e)), r.write(i);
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
				n = jo(e);
				break;
			case "Alphanumeric":
				n = Mo(e);
				break;
			case "Byte":
				n = No(e);
				break;
			case "Kanji":
				n = Po(e);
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
				let t = ko.getRSBlocks(e, r), n = Ao();
				for (let t = 0; t < s.length; t++) {
					let r = s[t];
					n.put(r.getMode(), 4), n.put(r.getLength(), Eo.getLengthInBits(r.getMode(), e)), r.write(n);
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
		return zo(n, n, function(t, n) {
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
So.stringToBytes = function(e) {
	let t = [];
	for (let n = 0; n < e.length; n += 1) {
		let r = e.charCodeAt(n);
		t.push(r & 255);
	}
	return t;
}, So.createStringToBytes = function(e, t) {
	let n = function() {
		let n = Lo(e), r = function() {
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
var Co = {
	MODE_NUMBER: 1,
	MODE_ALPHA_NUM: 2,
	MODE_8BIT_BYTE: 4,
	MODE_KANJI: 8
}, wo = {
	L: 1,
	M: 0,
	Q: 3,
	H: 2
}, To = {
	PATTERN000: 0,
	PATTERN001: 1,
	PATTERN010: 2,
	PATTERN011: 3,
	PATTERN100: 4,
	PATTERN101: 5,
	PATTERN110: 6,
	PATTERN111: 7
}, Eo = function() {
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
			case To.PATTERN000: return function(e, t) {
				return (e + t) % 2 == 0;
			};
			case To.PATTERN001: return function(e, t) {
				return e % 2 == 0;
			};
			case To.PATTERN010: return function(e, t) {
				return t % 3 == 0;
			};
			case To.PATTERN011: return function(e, t) {
				return (e + t) % 3 == 0;
			};
			case To.PATTERN100: return function(e, t) {
				return (Math.floor(e / 2) + Math.floor(t / 3)) % 2 == 0;
			};
			case To.PATTERN101: return function(e, t) {
				return e * t % 2 + e * t % 3 == 0;
			};
			case To.PATTERN110: return function(e, t) {
				return (e * t % 2 + e * t % 3) % 2 == 0;
			};
			case To.PATTERN111: return function(e, t) {
				return (e * t % 3 + (e + t) % 2) % 2 == 0;
			};
			default: throw "bad maskPattern:" + e;
		}
	}, r.getErrorCorrectPolynomial = function(e) {
		let t = Oo([1], 0);
		for (let n = 0; n < e; n += 1) t = t.multiply(Oo([1, Do.gexp(n)], 0));
		return t;
	}, r.getLengthInBits = function(e, t) {
		if (1 <= t && t < 10) switch (e) {
			case Co.MODE_NUMBER: return 10;
			case Co.MODE_ALPHA_NUM: return 9;
			case Co.MODE_8BIT_BYTE: return 8;
			case Co.MODE_KANJI: return 8;
			default: throw "mode:" + e;
		}
		else if (t < 27) switch (e) {
			case Co.MODE_NUMBER: return 12;
			case Co.MODE_ALPHA_NUM: return 11;
			case Co.MODE_8BIT_BYTE: return 16;
			case Co.MODE_KANJI: return 10;
			default: throw "mode:" + e;
		}
		else if (t < 41) switch (e) {
			case Co.MODE_NUMBER: return 14;
			case Co.MODE_ALPHA_NUM: return 13;
			case Co.MODE_8BIT_BYTE: return 16;
			case Co.MODE_KANJI: return 12;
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
}(), Do = function() {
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
}(), Oo = function(e, t) {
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
		for (let n = 0; n < r.getLength(); n += 1) for (let i = 0; i < e.getLength(); i += 1) t[n + i] ^= Do.gexp(Do.glog(r.getAt(n)) + Do.glog(e.getAt(i)));
		return Oo(t, 0);
	}, r.mod = function(e) {
		if (r.getLength() - e.getLength() < 0) return r;
		let t = Do.glog(r.getAt(0)) - Do.glog(e.getAt(0)), n = Array(r.getLength());
		for (let e = 0; e < r.getLength(); e += 1) n[e] = r.getAt(e);
		for (let r = 0; r < e.getLength(); r += 1) n[r] ^= Do.gexp(Do.glog(e.getAt(r)) + t);
		return Oo(n, 0).mod(e);
	}, r;
}, ko = function() {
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
			case wo.L: return e[(t - 1) * 4 + 0];
			case wo.M: return e[(t - 1) * 4 + 1];
			case wo.Q: return e[(t - 1) * 4 + 2];
			case wo.H: return e[(t - 1) * 4 + 3];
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
}(), Ao = function() {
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
}, jo = function(e) {
	let t = Co.MODE_NUMBER, n = e, r = {};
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
}, Mo = function(e) {
	let t = Co.MODE_ALPHA_NUM, n = e, r = {};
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
}, No = function(e) {
	let t = Co.MODE_8BIT_BYTE, n = So.stringToBytes(e), r = {};
	return r.getMode = function() {
		return t;
	}, r.getLength = function(e) {
		return n.length;
	}, r.write = function(e) {
		for (let t = 0; t < n.length; t += 1) e.put(n[t], 8);
	}, r;
}, Po = function(e) {
	let t = Co.MODE_KANJI, n = So.stringToBytes;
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
}, Fo = function() {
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
}, Io = function() {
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
}, Lo = function(e) {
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
}, Ro = function(e, t) {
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
		let s = Fo(), l = o(s);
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
}, zo = function(e, t, n) {
	let r = Ro(e, t);
	for (let i = 0; i < t; i += 1) for (let t = 0; t < e; t += 1) r.setPixel(t, i, n(t, i));
	let i = Fo();
	r.write(i);
	let a = Io(), o = i.toByteArray();
	for (let e = 0; e < o.length; e += 1) a.writeByte(o[e]);
	return a.flush(), "data:image/gif;base64," + a;
};
So.stringToBytes;
// src/QRCode.vue?vue&type=script&setup=true&lang.ts
var Bo = { class: "public-qr" }, Vo = ["aria-label", "viewBox"], Ho = ["width", "height"], Uo = ["d"], Wo = ["href"], Go = /* @__PURE__ */ Pn({
	__name: "QRCode",
	props: {
		url: {},
		label: {}
	},
	setup(e) {
		let t = e, n = ji(() => {
			let e = So(0, "M");
			e.addData(t.url), e.make();
			let n = e.getModuleCount();
			return Array.from({ length: n * n }, (t, r) => e.isDark(Math.floor(r / n), r % n));
		}), r = ji(() => Math.sqrt(n.value.length));
		return (t, i) => (Y(), X("figure", Bo, [(Y(), X("svg", {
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
		}, null, 8, Ho), Z("path", {
			d: n.value.flatMap((e, t) => e ? [`M${t % r.value} ${Math.floor(t / r.value)}h1v1h-1z`] : []).join(""),
			fill: "black"
		}, null, 8, Uo)], 8, Vo)), Z("figcaption", null, [
			oi(z(e.label), 1),
			i[0] ||= Z("br", null, null, -1),
			Z("a", { href: e.url }, z(e.url), 9, Wo)
		])]));
	}
});
// src/linkTools.ts
async function Ko(e, t = document.body) {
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
function qo(e, t) {
	let n = t.replaceAll("\\", "\\\\").replaceAll("[", "\\[").replaceAll("]", "\\]"), r = e.replaceAll("&", "&amp;").replaceAll("\"", "&quot;").replaceAll("<", "&lt;").replaceAll(">", "&gt;"), i = t.replaceAll("&", "&amp;").replaceAll("\"", "&quot;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
	return {
		url: e,
		markdown: `![${n}](${e})`,
		html: `<img src="${r}" alt="${i}">`,
		bbcode: `[img]${e}[/img]`
	};
}
// src/PublicCatalog.vue?vue&type=script&setup=true&lang.ts
var Jo = {
	key: 0,
	class: "public-catalog"
}, Yo = { class: "public-catalog-hero" }, Xo = { class: "sequence" }, Zo = { key: 0 }, Qo = {
	key: 1,
	class: "public-login-link",
	href: "#login-view"
}, $o = { key: 0 }, es = {
	class: "public-back",
	href: "/"
}, ts = {
	key: 0,
	role: "status"
}, ns = {
	class: "status-line error",
	role: "alert"
}, rs = {
	key: 1,
	class: "public-detail"
}, is = {
	class: "public-back",
	href: "/"
}, as = { class: "public-detail-main" }, os = { class: "public-tags" }, ss = { class: "public-facts" }, cs = ["href"], ls = { class: "public-link-tools" }, us = ["onClick"], ds = { key: 0 }, fs = ["aria-label"], ps = ["onClick"], ms = { key: 0 }, hs = {
	key: 1,
	role: "alert"
}, gs = {
	class: "sr-only",
	for: "public-query"
}, _s = ["placeholder", "disabled"], vs = {
	class: "sr-only",
	for: "public-tag"
}, ys = ["placeholder", "disabled"], bs = {
	class: "sr-only",
	for: "public-publisher"
}, xs = ["placeholder", "disabled"], Ss = {
	class: "sr-only",
	for: "public-type"
}, Cs = ["disabled"], ws = { value: "" }, Ts = { value: "image" }, Es = { value: "file" }, Ds = { value: "text" }, Os = ["disabled", "aria-label"], ks = { value: "latest" }, As = { value: "views" }, js = { value: "downloads" }, Ms = ["disabled"], Ns = ["disabled"], Ps = ["aria-label"], Fs = [
	"aria-pressed",
	"disabled",
	"onClick"
], Is = {
	key: 0,
	class: "status-line"
}, Ls = {
	key: 1,
	class: "status-line error",
	role: "alert"
}, Rs = {
	key: 2,
	class: "status-line",
	role: "status"
}, zs = {
	key: 3,
	class: "status-line error",
	role: "alert"
}, Bs = {
	key: 4,
	class: "public-empty"
}, Vs = ["href"], Hs = { class: "public-item-type" }, Us = {
	key: 1,
	class: "public-filename"
}, Ws = {
	key: 2,
	class: "public-item-tags"
}, Gs = ["disabled"], Ks = /* @__PURE__ */ Pn({
	__name: "PublicCatalog",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(""), r = /* @__PURE__ */ G(""), i = /* @__PURE__ */ G(""), a = /* @__PURE__ */ G(""), o = /* @__PURE__ */ G("latest"), s = /* @__PURE__ */ G("card"), c = [
			"list",
			"card",
			"gallery"
		], l = /* @__PURE__ */ G(!1), u = /* @__PURE__ */ G(!1), d = /* @__PURE__ */ G(!1), f = /* @__PURE__ */ G([]), p = /* @__PURE__ */ G(null), m = /* @__PURE__ */ G(null), h = /^\/r\/([A-Za-z0-9_-]{43})$/.exec(location.pathname)?.[1] ?? "", g = /* @__PURE__ */ G(""), _ = ji(() => m.value ? new URL(m.value.detail_path, location.origin).toString() : ""), v = /* @__PURE__ */ G(!!h), y = ji(() => !!h || v.value), b = {
			limit: "24",
			sort: "latest"
		}, x = 0, S = ji(() => t.value === "en" ? {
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
			eyebrow: "Public exchange",
			title: "Published resources",
			intro: "Browse files deliberately published for anonymous access.",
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
			eyebrow: "公开交换",
			title: "公开资源",
			intro: "浏览用户明确发布、允许匿名访问的文件。",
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
		function C(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function w(e) {
			v.value = e.detail?.public === !0, y.value || (x++, l.value = !1), v.value && f.value.length === 0 && !m.value && E();
		}
		function ee(e) {
			let n = new Date(e);
			return Number.isNaN(n.getTime()) ? "" : new Intl.DateTimeFormat(t.value, { dateStyle: "medium" }).format(n);
		}
		async function T(e) {
			if (!m.value) return;
			let t = qo(new URL(m.value.raw_path, location.origin).toString(), m.value.name);
			g.value = await Ko(t[e]) ? e : "failed";
		}
		async function te(e) {
			m.value && (g.value = await Ko(new URL(e === "detailUrl" ? m.value.detail_path : m.value.raw_path, location.origin).toString()) ? e : "failed");
		}
		async function E(e = !0, t = s.value) {
			if (l.value || !e && !p.value) return;
			let c = { ...b };
			if (e && !h) {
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
			!e && p.value && (c.cursor = p.value);
			let g = "";
			try {
				g = co(c);
			} catch {
				d.value = !0;
				return;
			}
			e && (s.value = t, t === "gallery" && (i.value = "image"), b = c, f.value = [], p.value = null);
			let _ = ++x;
			l.value = !0, u.value = !1, d.value = !1;
			try {
				if (h) {
					let e = await fetch(`/api/v1/publications/${encodeURIComponent(h)}`, {
						credentials: "omit",
						headers: { Accept: "application/json" }
					});
					if (e.status !== 200 || e.headers.get("Content-Type")?.split(";", 1)[0].trim().toLowerCase() !== "application/json") throw Error("detail request failed");
					let t = ao(await e.json());
					if (t.public_id !== h) throw Error("wrong detail target");
					_ === x && (m.value = t);
					return;
				}
				let t = await fetch(`/api/v1/publications?${g}`, {
					credentials: "omit",
					headers: { Accept: "application/json" }
				});
				if (t.status !== 200 || t.headers.get("Content-Type")?.split(";", 1)[0].trim().toLowerCase() !== "application/json") throw Error("list request failed");
				let n = oo(await t.json());
				if (_ !== x) return;
				f.value = e ? n.publications : f.value.concat(n.publications), p.value = n.next_cursor;
			} catch {
				if (_ !== x) return;
				m.value = null, u.value = !0;
			} finally {
				_ === x && (l.value = !1);
			}
		}
		function ne(e) {
			if (!l.value) {
				if (e === "gallery" && (b.type !== "image" || u.value && !f.value.length)) return void E(!0, e);
				s.value = e, e === "gallery" && (i.value = "image");
			}
		}
		function D() {
			n.value = "", r.value = "", i.value = "", a.value = "", o.value = "latest", s.value === "gallery" && (s.value = "card"), E();
		}
		return Wn(() => {
			window.addEventListener("gfs:locale", C), window.addEventListener("gfs:session", w), v.value = !!h || document.getElementById("login-view")?.hidden === !1, y.value && E();
		}), Gn(() => {
			x++, window.removeEventListener("gfs:locale", C), window.removeEventListener("gfs:session", w);
		}), (e, v) => y.value ? (Y(), X("main", Jo, [Z("header", Yo, [v[8] ||= Z("a", {
			class: "public-wordmark",
			href: "/",
			"aria-label": "GFS"
		}, "GFS", -1), Z("div", null, [
			Z("p", Xo, z(S.value.eyebrow), 1),
			Z("h1", null, z(Rt(h) ? m.value?.title || m.value?.name || S.value.detailTitle : S.value.title), 1),
			!Rt(h) || m.value?.description ? (Y(), X("p", Zo, z(Rt(h) ? m.value?.description : S.value.intro), 1)) : Q("", !0),
			Rt(h) ? Q("", !0) : (Y(), X("a", Qo, z(t.value === "en" ? "Manage files" : "管理文件"), 1))
		])]), Rt(h) && !m.value ? (Y(), X("section", $o, [Z("a", es, z(S.value.back), 1), l.value ? (Y(), X("p", ts, z(S.value.loading), 1)) : u.value ? (Y(), X(J, { key: 1 }, [Z("p", ns, z(S.value.detailError), 1), Z("button", {
			type: "button",
			class: "button button-secondary",
			onClick: v[0] ||= (e) => E()
		}, z(S.value.retry), 1)], 64)) : Q("", !0)])) : m.value ? (Y(), X("article", rs, [
			Z("a", is, z(S.value.back), 1),
			Z("div", as, [
				Z("p", null, [
					oi(z(S.value.publisher) + " ", 1),
					Z("strong", null, z(m.value.publisher), 1),
					oi(" · " + z(ee(m.value.published_at)), 1)
				]),
				Z("code", null, z(m.value.name), 1),
				m.value.type === "image" ? (Y(), Zr(xo, {
					key: m.value.raw_path,
					src: m.value.raw_path,
					name: m.value.name,
					unavailable: S.value.previewFailed
				}, null, 8, [
					"src",
					"name",
					"unavailable"
				])) : Q("", !0),
				Z("div", os, [(Y(!0), X(J, null, q(m.value.tags, (e) => (Y(), X("span", { key: e }, z(e), 1))), 128))])
			]),
			Z("dl", ss, [
				Z("div", null, [Z("dt", null, z(S.value.size), 1), Z("dd", null, z(Rt(_o)(m.value.size_bytes, t.value)), 1)]),
				Z("div", null, [Z("dt", null, z(S.value.viewCount), 1), Z("dd", null, z(m.value.view_count) + " " + z(S.value.viewsLabel), 1)]),
				Z("div", null, [Z("dt", null, z(S.value.downloadCount), 1), Z("dd", null, z(m.value.download_count) + " " + z(S.value.downloadsLabel), 1)])
			]),
			Z("a", {
				class: "button button-primary public-download",
				href: m.value.raw_path
			}, z(S.value.download), 9, cs),
			Z("div", ls, [(Y(), X(J, null, q(["detailUrl", "rawUrl"], (e) => Z("button", {
				key: e,
				class: "button button-quiet",
				type: "button",
				onClick: (t) => te(e)
			}, [oi(z(S.value[e]), 1), g.value === e ? (Y(), X("span", ds, " · " + z(S.value.copied), 1)) : Q("", !0)], 8, us)), 64))]),
			ni(Go, {
				url: _.value,
				label: S.value.qr
			}, null, 8, ["url", "label"]),
			m.value.type === "image" ? (Y(), X("div", {
				key: 0,
				class: "public-link-tools",
				"aria-label": S.value.url
			}, [(Y(), X(J, null, q([
				"markdown",
				"html",
				"bbcode"
			], (e) => Z("button", {
				key: e,
				class: "button button-quiet",
				type: "button",
				onClick: (t) => T(e)
			}, [oi(z(S.value[e]), 1), g.value === e ? (Y(), X("span", ms, " · " + z(S.value.copied), 1)) : Q("", !0)], 8, ps)), 64))], 8, fs)) : Q("", !0),
			g.value === "failed" ? (Y(), X("span", hs, z(S.value.copyFailed), 1)) : Q("", !0)
		])) : (Y(), X(J, { key: 2 }, [
			Z("form", {
				class: "public-search",
				role: "search",
				onSubmit: v[6] ||= Na((e) => E(!0), ["prevent"])
			}, [
				Z("label", gs, z(S.value.search), 1),
				K(Z("input", {
					id: "public-query",
					"onUpdate:modelValue": v[1] ||= (e) => n.value = e,
					type: "search",
					placeholder: S.value.search,
					maxlength: "510",
					disabled: l.value
				}, null, 8, _s), [[$, n.value]]),
				Z("label", vs, z(S.value.tag), 1),
				K(Z("input", {
					id: "public-tag",
					"onUpdate:modelValue": v[2] ||= (e) => r.value = e,
					type: "search",
					placeholder: S.value.tag,
					maxlength: "510",
					disabled: l.value
				}, null, 8, ys), [[$, r.value]]),
				Z("label", bs, z(S.value.filterPublisher), 1),
				K(Z("input", {
					id: "public-publisher",
					"onUpdate:modelValue": v[3] ||= (e) => a.value = e,
					type: "search",
					placeholder: S.value.filterPublisher,
					maxlength: "382",
					disabled: l.value
				}, null, 8, xs), [[$, a.value]]),
				Z("label", Ss, z(S.value.type), 1),
				K(Z("select", {
					id: "public-type",
					"onUpdate:modelValue": v[4] ||= (e) => i.value = e,
					disabled: l.value || s.value === "gallery"
				}, [
					Z("option", ws, z(S.value.allTypes), 1),
					Z("option", Ts, z(S.value.image), 1),
					Z("option", Es, z(S.value.file), 1),
					Z("option", Ds, z(S.value.text), 1)
				], 8, Cs), [[Ea, i.value]]),
				K(Z("select", {
					id: "public-sort",
					"onUpdate:modelValue": v[5] ||= (e) => o.value = e,
					disabled: l.value,
					"aria-label": t.value === "en" ? "Sort publications" : "公开资源排序"
				}, [
					Z("option", ks, z(S.value.latest), 1),
					Z("option", As, z(S.value.views), 1),
					Z("option", js, z(S.value.downloads), 1)
				], 8, Os), [[Ea, o.value]]),
				Z("button", {
					class: "button button-primary",
					type: "submit",
					disabled: l.value
				}, z(S.value.submit), 9, Ms),
				Z("button", {
					class: "button button-quiet",
					type: "button",
					disabled: l.value,
					onClick: D
				}, z(S.value.reset), 9, Ns)
			], 32),
			Z("div", {
				class: "resource-views",
				role: "group",
				"aria-label": S.value.view
			}, [(Y(), X(J, null, q(c, (e) => Z("button", {
				key: e,
				class: "button button-quiet",
				type: "button",
				"aria-pressed": s.value === e,
				disabled: l.value,
				onClick: (t) => ne(e)
			}, z(S.value[e]), 9, Fs)), 64))], 8, Ps),
			s.value === "gallery" ? (Y(), X("p", Is, z(S.value.galleryHint), 1)) : Q("", !0),
			d.value ? (Y(), X("p", Ls, z(S.value.invalid), 1)) : Q("", !0),
			l.value ? (Y(), X("p", Rs, z(S.value.loading), 1)) : u.value ? (Y(), X("p", zs, z(S.value.error), 1)) : Q("", !0),
			!l.value && !u.value && f.value.length === 0 ? (Y(), X("p", Bs, z(S.value.empty), 1)) : Q("", !0),
			f.value.length ? (Y(), X("ul", {
				key: 5,
				class: se(["public-grid", `public-${s.value}`]),
				"aria-live": "polite"
			}, [(Y(!0), X(J, null, q(f.value, (e) => (Y(), X("li", { key: e.public_id }, [Z("a", { href: e.detail_path }, [
				s.value === "gallery" && e.type === "image" ? (Y(), Zr(xo, {
					key: e.raw_path,
					src: e.raw_path,
					name: e.name,
					unavailable: S.value.previewFailed
				}, null, 8, [
					"src",
					"name",
					"unavailable"
				])) : Q("", !0),
				Z("span", Hs, z(S.value[e.type]), 1),
				Z("h2", null, z(e.title || e.name), 1),
				e.title ? (Y(), X("p", Us, z(S.value.filename) + ": " + z(e.name), 1)) : Q("", !0),
				e.tags.length ? (Y(), X("p", Ws, z(S.value.tags) + ": " + z(e.tags.join(" · ")), 1)) : Q("", !0),
				Z("p", null, z(e.description), 1),
				Z("footer", null, [Z("span", null, z(e.publisher), 1), Z("span", null, z(Rt(_o)(e.size_bytes, t.value)), 1)])
			], 8, Vs)]))), 128))], 2)) : Q("", !0),
			p.value ? (Y(), X("button", {
				key: 6,
				class: "button button-secondary public-more",
				type: "button",
				disabled: l.value,
				onClick: v[7] ||= (e) => E(!1)
			}, z(S.value.more), 9, Gs)) : Q("", !0)
		], 64))])) : Q("", !0);
	}
});
// src/resources.ts
function qs(e, t) {
	return t.action === "recycle" ? e.state === "recycled" : e.state === "active" ? t.action === "move" ? e.folder_id === t.folder_id : t.tag_ids.every((n) => e.tag_ids.includes(n) === (t.action === "add_tags")) : !1;
}
async function Js(e, t, n, r, i) {
	if (!e.length || e.length > 100 || new Set(e.map((e) => e.id)).size !== e.length || e.some((e) => !Zs(e.id))) throw Error("invalid batch targets");
	if (![
		"move",
		"recycle",
		"add_tags",
		"remove_tags"
	].includes(t.action) || (t.action === "move" ? !Zs(t.folder_id) : t.action !== "recycle" && (!t.tag_ids.length || t.tag_ids.length > 100 || t.tag_ids.some((e, n) => !Zs(e) || n > 0 && e <= t.tag_ids[n - 1])))) throw Error("invalid batch action");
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
				if (e.resource = oc(i, e.id, "active"), !qs(e.resource, t)) throw Error("unapplied patch");
			} catch {
				throw {
					status: 200,
					code: "response_contract_mismatch"
				};
			}
			e.state = "success";
		} catch (i) {
			if (!r()) break;
			let a = Ys(i), o = typeof a?.status == "number" ? a.status : 0;
			if (e.code = typeof a?.code == "string" ? a.code : "", e.code !== "resource_mutation_busy" && (o === 0 || o >= 500 || e.code === "response_contract_mismatch")) {
				e.state = "uncertain";
				try {
					let i = oc(await n.getResource(e.id), e.id);
					if (!r()) break;
					qs(i, t) && (e.resource = i, e.state = "success", e.code = "");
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
function Ys(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function Xs(e, t) {
	let n = Object.keys(e).sort(), r = [...t].sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function Zs(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function Qs(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function $s(e, t) {
	return typeof e == "string" && [...e].length <= t && !/\p{Cc}/u.test(e);
}
function ec(e) {
	return $s(e, 1024) && e.length > 0 && e.trim() === e && !/[\\/]/.test(e) && new TextEncoder().encode(e).length <= 1024;
}
function tc(e, t) {
	return $s(e, 255) && e.length > 0 && e.trim() === e && (t || !/[\\/]/.test(e));
}
function nc(e, t) {
	let n = new TextEncoder().encode(e), r = new TextEncoder().encode(t);
	for (let e = 0; e < Math.min(n.length, r.length); e++) if (n[e] !== r[e]) return n[e] - r[e];
	return n.length - r.length;
}
function rc(e, t) {
	let n = Ys(e), r = [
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
	if (!n || !Xs(n, r) || !Zs(n.id) || !Zs(n.folder_id) || !ec(n.name) || !$s(n.title, 255) || !$s(n.description, 4096) || !Array.isArray(i) || i.length > 100 || i.some((e, t) => !Zs(e) || t > 0 && Number(e) <= Number(i[t - 1])) || n.type !== "file" && n.type !== "text" || n.state !== "active" && n.state !== "recycled" || t !== void 0 && n.state !== t || !Number.isSafeInteger(n.size_bytes) || Number(n.size_bytes) < 0 || !Qs(n.created_at) || !Qs(n.updated_at)) throw Error("invalid resource response");
	return n;
}
function ic(e) {
	let t = Ys(e);
	if (!t || !Xs(t, [
		"id",
		"parent_id",
		"name",
		"created_at",
		"updated_at"
	]) || !Zs(t.id) || !(t.parent_id === null && t.name === null || Zs(t.parent_id) && tc(t.name, !1)) || !Qs(t.created_at) || !Qs(t.updated_at)) throw Error("invalid folder response");
	return t;
}
function ac(e) {
	let t = Ys(e);
	if (!t || !Xs(t, [
		"id",
		"name",
		"created_at",
		"updated_at"
	]) || !Zs(t.id) || !tc(t.name, !0) || !Qs(t.created_at) || !Qs(t.updated_at)) throw Error("invalid tag response");
	return t;
}
function oc(e, t, n) {
	let r = Ys(e);
	if (!Zs(t) || !r || !Xs(r, ["resource"])) throw Error("invalid resource response");
	let i = rc(r.resource, n);
	if (i.id !== t) throw Error("invalid resource response");
	return i;
}
function sc(e, t) {
	let n = Ys(e);
	if (!n || !Xs(n, [
		"resources",
		"has_more",
		"next_cursor"
	]) || !Array.isArray(n.resources) || typeof n.has_more != "boolean" || !(n.next_cursor === null || typeof n.next_cursor == "string" && n.next_cursor.length > 0 && n.next_cursor.length <= 4096) || n.has_more !== (n.next_cursor !== null)) throw Error("invalid resource list response");
	let r = n.resources.map((e) => rc(e, t));
	if (new Set(r.map((e) => e.id)).size !== r.length) throw Error("invalid resource list response");
	return {
		resources: r,
		has_more: n.has_more,
		next_cursor: n.next_cursor
	};
}
function cc(e, t) {
	let n = Ys(e);
	if (!n || !Xs(n, ["folder"]) || t !== void 0 && !Zs(t)) throw Error("invalid folder response");
	let r = ic(n.folder);
	if (t !== void 0 && r.id !== t) throw Error("invalid folder response");
	return r;
}
function lc(e) {
	let t = cc(e);
	if (t.parent_id !== null || t.name !== null) throw Error("invalid folder response");
	return t;
}
function uc(e, t) {
	let n = Ys(e);
	if (!Zs(t) || !n || !Xs(n, ["folders"]) || !Array.isArray(n.folders)) throw Error("invalid folder list response");
	let r = n.folders.map(ic);
	if (r.some((e, n) => e.parent_id !== t || e.name === null || n > 0 && nc(r[n - 1].name, e.name) >= 0) || new Set(r.map((e) => e.id)).size !== r.length) throw Error("invalid folder list response");
	return r;
}
function dc(e, t) {
	let n = Ys(e);
	if (!n || !Xs(n, ["tag"]) || t !== void 0 && !Zs(t)) throw Error("invalid tag response");
	let r = ac(n.tag);
	if (t !== void 0 && r.id !== t) throw Error("invalid tag response");
	return r;
}
function fc(e) {
	let t = Ys(e);
	if (!t || !Xs(t, ["tags"]) || !Array.isArray(t.tags)) throw Error("invalid tag list response");
	let n = t.tags.map(ac);
	if (n.some((e, t) => t > 0 && nc(n[t - 1].name, e.name) >= 0) || new Set(n.map((e) => e.id)).size !== n.length) throw Error("invalid tag list response");
	return n;
}
function pc(e, t) {
	let n = Ys(e);
	if (!Zs(t) || !n || !Xs(n, ["deleted_tag_id"]) || n.deleted_tag_id !== t) throw Error("invalid tag deletion response");
	return t;
}
function mc(e = {}) {
	let t = new URLSearchParams({
		state: "active",
		limit: "20"
	});
	if (e.folderID !== void 0) {
		if (!Zs(e.folderID)) throw Error("invalid resource query");
		t.set("folder_id", String(e.folderID));
	}
	if (e.query !== void 0) {
		if (!tc(e.query, !0)) throw Error("invalid resource query");
		t.set("q", e.query);
	}
	if (e.tagID !== void 0) {
		if (!Zs(e.tagID)) throw Error("invalid resource query");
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
var hc = [
	"can_login",
	"can_upload_web",
	"can_upload_api",
	"can_publish_public",
	"can_create_private_share",
	"can_share_folder",
	"can_create_api_token"
], gc = [
	"storage_quota_bytes",
	"max_file_size_bytes",
	"max_file_count",
	"monthly_egress_bytes",
	"download_bandwidth_bps",
	"max_share_lifetime_seconds",
	"max_share_downloads"
];
function _c(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function vc(e, t) {
	let n = [...t].sort(), r = Object.keys(e).sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function yc(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function bc(e) {
	return Number.isSafeInteger(e) && Number(e) >= 0;
}
function xc(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function Sc(e, t) {
	return typeof e == "string" && e.length > 0 && [...e].length <= t && e.trim() === e && !/\p{Cc}/u.test(e);
}
function Cc(e, t) {
	let n = _c(e);
	return !n || !vc(n, [...hc]) || !hc.every((e) => t && n[e] === null || typeof n[e] == "boolean") ? null : n;
}
function wc(e, t) {
	let n = _c(e);
	return !n || !vc(n, [...gc]) || !gc.every((e) => t && n[e] === null || bc(n[e])) ? null : n;
}
function Tc(e) {
	let t = _c(e);
	return t && vc(t, [
		"id",
		"name",
		"system_key",
		"status",
		"policy_version"
	]) && yc(t.id) && Sc(t.name, 255) && (t.system_key === null || t.system_key === "default_admin" || t.system_key === "default_user") && (t.status === "active" || t.status === "disabled") && yc(t.policy_version) ? t : null;
}
function Ec(e) {
	let t = _c(e), n = Cc(t?.capabilities, !1), r = wc(t?.numeric_limits, !1);
	if (!t || !vc(t, [
		"id",
		"name",
		"system_key",
		"status",
		"policy_version",
		"capabilities",
		"numeric_limits",
		"created_at",
		"updated_at"
	]) || !yc(t.id) || !Sc(t.name, 255) || t.system_key !== null && t.system_key !== "default_admin" && t.system_key !== "default_user" || t.status !== "active" && t.status !== "disabled" || !yc(t.policy_version) || !n || !r || !xc(t.created_at) || !xc(t.updated_at)) throw Error("invalid group response");
	return t;
}
function Dc(e) {
	let t = _c(e);
	if (!t || !vc(t, [
		"id",
		"username",
		"role",
		"status",
		"group",
		"created_at",
		"updated_at"
	]) || !yc(t.id) || !Sc(t.username, 191) || t.role !== "admin" && t.role !== "user" || t.status !== "active" && t.status !== "disabled" || !Tc(t.group) || !xc(t.created_at) || !xc(t.updated_at)) throw Error("invalid user response");
	return t;
}
function Oc(e, t, n) {
	let r = _c(e), i = _c(r?.resource);
	if (!r || !vc(r, [
		"owner_user_id",
		"resource",
		"publication_state"
	]) || !yc(r.owner_user_id) || !yc(i?.id) || n !== void 0 && r.owner_user_id !== n) throw Error("invalid admin resource item");
	let a = oc({ resource: r.resource }, t ?? i.id);
	return {
		owner_user_id: r.owner_user_id,
		resource: a,
		publication_state: so(r.publication_state, a.id)
	};
}
function kc(e, t = null) {
	let n = _c(e);
	if (!n || !vc(n, [
		"resources",
		"has_more",
		"next_before_id"
	]) || !Array.isArray(n.resources) || typeof n.has_more != "boolean" || !(n.next_before_id === null || yc(n.next_before_id)) || n.has_more !== (n.next_before_id !== null) || n.resources.length > 100) throw Error("invalid admin resource page response");
	let r = n.resources.map((e) => Oc(e));
	if (t !== null && !yc(t) || r.some((e) => t !== null && e.resource.id >= t) || r.some((e, t) => t > 0 && e.resource.id >= r[t - 1].resource.id) || n.has_more && (r.length === 0 || n.next_before_id !== r.at(-1)?.resource.id)) throw Error("invalid admin resource cursor");
	return {
		resources: r,
		has_more: n.has_more,
		next_before_id: n.next_before_id
	};
}
function Ac(e, t, n, r, i = "", a = t.publication) {
	let o = so(e, t.resource_id), s = t.publication, c = o.publication, l = !1;
	if (n === "publish" || n === "clear-publish" ? l = !s && (n === "publish" ? !t.active_block : !!t.active_block) && !o.active_block && !(!c || c.state !== "active" || c.publisher !== r || a && (c.id === a.id || c.public_id === a.public_id)) : n === "clear" ? l = !s && !!t.active_block && !c && !o.active_block : n === "revoke" ? l = !!s && !c && o.active_block?.reason === i : s && c && !t.active_block && !o.active_block && (l = c.id === s.id && c.publisher === s.publisher && c.published_at === s.published_at && (n === "rotate" ? s.state !== "hidden" && c.state === s.state && c.public_id !== s.public_id : c.public_id === s.public_id && (n === "hide" ? s.state === "active" && c.state === "hidden" : s.state === "hidden" && c.state === "active"))), !l) throw Error("publication outcome cannot be verified");
	return o;
}
function jc(e, t, n) {
	let r = _c(e);
	if (!r || !vc(r, [
		t,
		"has_more",
		"next_before_id"
	]) || !Array.isArray(r[t]) || typeof r.has_more != "boolean" || !(r.next_before_id === null || yc(r.next_before_id)) || r.has_more !== (r.next_before_id !== null)) throw Error("invalid admin page response");
	let i = t === "groups" ? r[t].map(Ec) : r[t].map(Dc);
	if (n !== null && !yc(n) || i.some((e) => n !== null && e.id >= n) || i.some((e, t) => t > 0 && e.id >= i[t - 1].id) || r.has_more && (i.length === 0 || r.next_before_id !== i.at(-1)?.id)) throw Error("invalid admin page response");
	return {
		[t]: i,
		has_more: r.has_more,
		next_before_id: r.next_before_id
	};
}
function Mc(e, t = null) {
	return jc(e, "groups", t);
}
function Nc(e, t = null) {
	return jc(e, "users", t);
}
function Pc(e, t) {
	let n = _c(t), r = _c(e);
	return n ? !!r && Object.entries(n).every(([e, t]) => Pc(r?.[e], t)) : e === t;
}
function Fc(e, t = {}) {
	let n = _c(e);
	if (!n || !vc(n, ["group"])) throw Error("invalid group response");
	let r = Ec(n.group);
	if (!Pc(r, t)) throw Error("invalid group target response");
	return r;
}
function Ic(e, t = {}) {
	let n = _c(e);
	if (!n || !vc(n, ["user"])) throw Error("invalid user response");
	let r = Dc(n.user);
	if (!Pc(r, t)) throw Error("invalid user target response");
	return r;
}
function Lc(e, t = {}) {
	let n = _c(e), r = _c(n?.policy_override), i = Cc(r?.capabilities, !0), a = wc(r?.numeric_limits, !0);
	if (!n || !vc(n, ["policy_override"]) || !r || !vc(r, [
		"user_id",
		"policy_version",
		"capabilities",
		"numeric_limits",
		"created_at",
		"updated_at"
	]) || !yc(r.user_id) || !yc(r.policy_version) || !i || !a || !xc(r.created_at) || !xc(r.updated_at)) throw Error("invalid policy override response");
	if (!Pc(r, t)) throw Error("invalid policy override target response");
	return r;
}
function Rc(e, t) {
	let n = _c(e);
	if (!yc(t) || !n || !vc(n, ["deleted_group_id"]) || n.deleted_group_id !== t) throw Error("invalid group deletion response");
	return t;
}
// src/AdminPanel.vue?vue&type=script&setup=true&lang.ts
var zc = {
	key: 0,
	class: "admin-panel",
	"aria-labelledby": "admin-title"
}, Bc = { class: "admin-heading" }, Vc = { class: "sequence" }, Hc = { id: "admin-title" }, Uc = ["disabled"], Wc = {
	key: 1,
	class: "status-line error",
	role: "alert"
}, Gc = {
	key: 2,
	class: "status-line error",
	role: "alert"
}, Kc = {
	key: 3,
	class: "status-line error",
	role: "alert"
}, qc = {
	key: 4,
	class: "status-line error",
	role: "alert"
}, Jc = {
	key: 5,
	class: "status-line",
	role: "status"
}, Yc = {
	key: 6,
	class: "admin-stats",
	"aria-labelledby": "admin-stats-title"
}, Xc = { id: "admin-stats-title" }, Zc = ["disabled"], Qc = { class: "sr-only" }, $c = {
	key: 0,
	class: "admin-card"
}, el = { class: "admin-note" }, tl = { class: "admin-actions" }, nl = ["disabled"], rl = { class: "admin-grid" }, il = { class: "admin-card" }, al = {
	value: "",
	disabled: ""
}, ol = ["value"], sl = ["disabled"], cl = { class: "admin-card" }, ll = { value: "active" }, ul = { value: "disabled" }, dl = { class: "admin-policy" }, fl = ["onUpdate:modelValue"], pl = { class: "admin-limits" }, ml = ["onUpdate:modelValue"], hl = ["disabled"], gl = { class: "admin-card" }, _l = { class: "admin-section-heading" }, vl = {
	key: 0,
	class: "admin-empty"
}, yl = { class: "admin-list" }, bl = ["onSubmit"], xl = { class: "admin-identity" }, Sl = { class: "admin-inline" }, Cl = ["onUpdate:modelValue"], wl = ["onUpdate:modelValue"], Tl = { value: "active" }, El = { value: "disabled" }, Dl = { class: "admin-policy" }, Ol = ["onUpdate:modelValue"], kl = { class: "admin-limits" }, Al = ["onUpdate:modelValue"], jl = { class: "admin-actions" }, Ml = ["disabled"], Nl = ["disabled", "onClick"], Pl = {
	key: 1,
	class: "admin-note"
}, Fl = ["disabled"], Il = { class: "admin-card admin-resources" }, Ll = { class: "admin-section-heading" }, Rl = {
	key: 0,
	class: "admin-empty"
}, zl = { class: "admin-list" }, Bl = ["data-resource-id"], Vl = { class: "admin-identity" }, Hl = { class: "admin-resource-facts" }, Ul = {
	key: 0,
	class: "admin-note"
}, Wl = { key: 1 }, Gl = { key: 2 }, Kl = {
	key: 0,
	class: "admin-publication-id"
}, ql = { class: "admin-actions" }, Jl = ["onClick"], Yl = ["onClick"], Xl = ["onClick"], Zl = ["onClick"], Ql = ["onClick"], $l = ["onClick"], eu = ["onClick"], tu = ["onSubmit"], nu = ["onUpdate:modelValue"], ru = {
	class: "button button-danger",
	type: "submit",
	"data-govern": "revoke"
}, iu = ["disabled"], au = { class: "admin-card" }, ou = { class: "admin-section-heading" }, su = {
	key: 0,
	class: "admin-empty"
}, cu = { class: "admin-list" }, lu = { class: "admin-identity" }, uu = { class: "admin-inline" }, du = [
	"value",
	"disabled",
	"onChange"
], fu = ["value"], pu = ["disabled", "onClick"], mu = ["disabled", "onClick"], hu = ["disabled"], gu = {
	key: 1,
	class: "admin-card"
}, _u = { class: "admin-section-heading" }, vu = { class: "admin-note" }, yu = { class: "admin-policy admin-override" }, bu = ["onUpdate:modelValue"], xu = { value: "" }, Su = { value: "true" }, Cu = { value: "false" }, wu = { class: "admin-limits admin-override" }, Tu = ["onUpdate:modelValue", "placeholder"], Eu = { class: "admin-actions" }, Du = ["disabled"], Ou = ["disabled"], ku = /* @__PURE__ */ Pn({
	__name: "AdminPanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G(!1), o = /* @__PURE__ */ G(!1), s = /* @__PURE__ */ G(!1), c = /* @__PURE__ */ G(!1), l = /* @__PURE__ */ G(!1), u = null, d = /* @__PURE__ */ G(null), f = /* @__PURE__ */ G(null), p = /* @__PURE__ */ G(!1), m = /* @__PURE__ */ G([]), h = /* @__PURE__ */ G([]), g = /* @__PURE__ */ G(null), _ = /* @__PURE__ */ G(null), v = /* @__PURE__ */ G([]), y = /* @__PURE__ */ G(!1), b = /* @__PURE__ */ G(null), x = /* @__PURE__ */ G({}), S = /* @__PURE__ */ new Map(), C = /* @__PURE__ */ G(!1), w = /* @__PURE__ */ G(!1), ee = /* @__PURE__ */ G(null), T = /* @__PURE__ */ G(null), te = /* @__PURE__ */ G(""), E = /* @__PURE__ */ G(""), ne = /* @__PURE__ */ G({}), D = /* @__PURE__ */ G(re()), O = /* @__PURE__ */ G({
			username: "",
			password: "",
			group_id: ""
		}), k = /* @__PURE__ */ G(ie()), A = 0, j = 0, M = ji(() => t.value === "en" ? {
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
		}), N = ji(() => t.value === "en" ? {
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
		}), P = ji(() => t.value === "en" ? {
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
		function re() {
			return {
				name: "",
				status: "active",
				capabilities: Object.fromEntries(hc.map((e) => [e, !0])),
				numeric_limits: Object.fromEntries(gc.map((e) => [e, 0]))
			};
		}
		function ie() {
			return {
				capabilities: Object.fromEntries(hc.map((e) => [e, ""])),
				numeric_limits: Object.fromEntries(gc.map((e) => [e, ""]))
			};
		}
		function F(e) {
			return {
				name: e.name,
				status: e.status,
				capabilities: { ...e.capabilities },
				numeric_limits: { ...e.numeric_limits }
			};
		}
		function I(e, t) {
			E.value = e, te.value = t;
		}
		function ae(e) {
			return typeof e == "object" && e && "code" in e && typeof e.code == "string" ? e.code : "";
		}
		function oe(e) {
			a.value = e, window.dispatchEvent(new CustomEvent("gfs:admin-busy", { detail: { busy: e } }));
		}
		function ce() {
			A++, i.value = !1, oe(!1), l.value = !1, u = null, s.value = !1, c.value = !1, p.value = !1, f.value = null, o.value = !1, d.value = null, m.value = [], h.value = [], v.value = [], x.value = {}, S.clear(), g.value = null, _.value = null, C.value = !1, w.value = !1, y.value = !1, ee.value = null, T.value = null, b.value = null, ne.value = {}, D.value = re(), O.value = {
				username: "",
				password: "",
				group_id: ""
			}, k.value = ie(), I("", "");
		}
		function le(e) {
			if (!e || typeof e != "object" || Array.isArray(e)) throw Error("invalid indexing setting");
			let t = e;
			if (Object.keys(t).sort().join() !== "enabled,version" || typeof t.enabled != "boolean" || !Number.isSafeInteger(t.version) || Number(t.version) <= 0) throw Error("invalid indexing setting");
			return {
				enabled: t.enabled,
				version: Number(t.version)
			};
		}
		async function ue() {
			let e = le(await be(window.gfsAdminAPI.getIndexing()));
			return f.value = e, p.value = !1, e;
		}
		async function de() {
			try {
				await ue();
			} catch {
				f.value = null, p.value = !0;
			}
		}
		async function L() {
			let e = f.value;
			!e || a.value || l.value || !e.enabled && !window.confirm(M.value.indexingConfirm) || await V(async () => {
				let t = le(await be(window.gfsAdminAPI.setIndexing(!e.enabled, e.version)));
				if (t.enabled === e.enabled || t.version !== e.version + 1) throw Error("invalid indexing response");
				f.value = t;
			}, async () => {
				let t = await ue();
				if (t.enabled !== !e.enabled || t.version !== e.version + 1) throw Error("indexing result uncertain");
			});
		}
		function R(e) {
			return ne.value[e.id] ?? (ne.value[e.id] = F(e));
		}
		async function fe() {
			if (!n.value || !r.value || i.value || a.value) return;
			let e = A;
			i.value = !0, o.value = !1, c.value = !1;
			try {
				let [t, r, i] = await Promise.all([
					window.gfsAdminAPI.listGroups(null),
					window.gfsAdminAPI.listUsers(null),
					window.gfsAdminAPI.listAdminResources(null).then((e) => kc(e)).catch(() => null)
				]), a = Mc(t), o = Nc(r), s = i;
				if (!n.value || e !== A) return;
				m.value = a.groups, h.value = o.users, c.value = !s, s && (v.value = s.resources, Ce(), y.value = s.has_more, b.value = s.next_before_id), C.value = a.has_more, ee.value = a.next_before_id, w.value = o.has_more, T.value = o.next_before_id, ne.value = Object.fromEntries(m.value.map((e) => [e.id, F(e)])), g.value && await Ne(g.value), l.value && u && (await u(), e === A && (l.value = !1, u = null, I("success", M.value.saved)));
			} catch {
				n.value && e === A && (o.value = !0);
			} finally {
				e === A && (i.value = !1);
			}
		}
		async function pe() {
			if (!y.value || i.value || a.value) return;
			let e = A, t = b.value;
			i.value = !0, o.value = !1;
			try {
				let n = kc(await window.gfsAdminAPI.listAdminResources(t), t);
				if (e !== A) return;
				v.value = [...v.value, ...n.resources], Ce(), y.value = n.has_more, b.value = n.next_before_id, c.value = !1;
			} catch {
				e === A && (c.value = !0);
			} finally {
				e === A && (i.value = !1);
			}
		}
		async function me() {
			let e = A, t = ++j;
			s.value = !1;
			try {
				let n = ho(await window.gfsAdminAPI.stats());
				t === j && e === A && r.value && (d.value = n);
			} catch {
				t === j && e === A && (d.value = null, s.value = !0);
			}
		}
		function he() {
			fe(), me(), de();
		}
		async function ge() {
			if (!C.value || i.value || a.value) return;
			let e = A, t = ee.value;
			i.value = !0, o.value = !1;
			try {
				let n = Mc(await window.gfsAdminAPI.listGroups(t), t);
				if (e !== A) return;
				m.value = [...m.value, ...n.groups], C.value = n.has_more, ee.value = n.next_before_id, n.groups.forEach((e) => R(e));
			} catch {
				e === A && (o.value = !0);
			} finally {
				e === A && (i.value = !1);
			}
		}
		async function _e() {
			if (!w.value || i.value || a.value) return;
			let e = A, t = T.value;
			i.value = !0, o.value = !1;
			try {
				let n = Nc(await window.gfsAdminAPI.listUsers(t), t);
				if (e !== A) return;
				h.value = [...h.value, ...n.users], w.value = n.has_more, T.value = n.next_before_id;
			} catch {
				e === A && (o.value = !0);
			} finally {
				e === A && (i.value = !1);
			}
		}
		let ve = (e) => _o(e, t.value);
		function B(e) {
			let t = typeof e == "object" && e && "status" in e ? Number(e.status) : 0;
			return ![
				400,
				401,
				403,
				404,
				409,
				429
			].includes(t) || ae(e) === "response_contract_mismatch";
		}
		function ye() {
			return t.value === "en" ? "Outcome uncertain. Do not repeat the operation. Refresh to verify; creation needs manual reconciliation before starting a new session." : "操作结果不确定，请勿重复提交。刷新复查；创建操作需人工核对后再开始新会话。";
		}
		async function be(e) {
			let t = A, n = await e;
			if (t !== A || !r.value) throw Error("stale administrator session");
			return n;
		}
		async function V(e, t = null) {
			if (!r.value || a.value || i.value || l.value) return;
			let n = A;
			oe(!0), o.value = !1, I("", "");
			try {
				await e(), n === A && I("success", M.value.saved);
			} catch (e) {
				if (n !== A || !r.value) return;
				if (B(e)) {
					if (l.value = !0, u = t, I("error", ye()), t) try {
						await t(), n === A && (l.value = !1, u = null, I("success", M.value.saved));
					} catch {}
				} else I("error", ae(e) === "conflict" ? M.value.conflict : M.value.error);
			} finally {
				n === A && oe(!1);
			}
		}
		function xe(e) {
			m.value = m.value.map((t) => t.id === e.id ? e : t), ne.value[e.id] = F(e);
		}
		function Se(e) {
			h.value = h.value.map((t) => t.id === e.id ? e : t), g.value?.id === e.id && (g.value = e);
		}
		function Ce() {
			for (let e of v.value) e.publication_state.publication && S.set(e.resource.id, { ...e.publication_state.publication });
		}
		function we(e) {
			v.value = v.value.map((t) => t.resource.id === e.resource.id ? e : t), Ce();
		}
		async function Te(e) {
			return Oc(await be(window.gfsAdminAPI.getAdminResource(e.resource.id)), e.resource.id, e.owner_user_id);
		}
		async function H(e) {
			if (a.value || i.value || l.value) return;
			let t = A;
			i.value = !0;
			try {
				we(await Te(e)), c.value = !1;
			} catch {
				t === A && (c.value = !0);
			} finally {
				t === A && (i.value = !1);
			}
		}
		async function U(e, n) {
			if (a.value || i.value || l.value) return;
			let r = A, o = {
				...e.publication_state,
				publication: e.publication_state.publication ? { ...e.publication_state.publication } : null,
				active_block: e.publication_state.active_block ? { ...e.publication_state.active_block } : null
			}, s = S.get(e.resource.id) ?? null, u = document.getElementById("account-name")?.textContent ?? "", d = x.value[e.resource.id] ?? "";
			if (n === "revoke" && (!d || [...d].length > 1024 || d.trim() !== d || /\p{Cc}/u.test(d))) {
				I("error", M.value.reason);
				return;
			}
			let f = {
				publish: M.value.publish,
				rotate: M.value.rotate,
				revoke: M.value.revoke,
				"clear-publish": M.value.clearPublish
			};
			if (n in f) {
				let r = t.value === "en" ? n === "revoke" ? "The old URLs can never be restored." : n === "rotate" ? "Old URLs will stop working." : "This makes the resource publicly accessible." : n === "revoke" ? "旧链接将永久失效，不能恢复。" : n === "rotate" ? "旧链接将立即失效。" : "资源将可被匿名访问。";
				if (!window.confirm(`${f[n]}: ${e.resource.name}? ${r}`)) return;
			}
			let p = (e) => Ac(e, o, n, u, d, s);
			await V(async () => {
				try {
					let t = n === "publish" ? window.gfsAdminAPI.publishResource(e.resource.id) : n === "clear" || n === "clear-publish" ? window.gfsAdminAPI.clearPublicationBlock(e.resource.id, n === "clear-publish") : window.gfsAdminAPI.mutatePublication(o.publication.id, n, d), r = p(await be(t));
					we({
						...e,
						publication_state: r
					}), delete x.value[e.resource.id];
				} catch (t) {
					if (r === A && ae(t) === "conflict") try {
						we(await Te(e));
					} catch {
						r === A && (c.value = !0);
					}
					throw t;
				}
			}, async () => {
				let t = await Te(e);
				if (n === "publish" || n === "clear-publish") throw we(t), Error("new generation identity was not received; manual reconciliation required");
				p(t.publication_state), we(t), delete x.value[e.resource.id];
			});
		}
		async function Ee(e) {
			let t = null;
			for (; r.value;) {
				let n = Nc(await be(window.gfsAdminAPI.listUsers(t)), t), r = n.users.find((t) => t.id === e);
				if (r) return r;
				if (!n.has_more || n.users.at(-1).id < e) break;
				t = n.next_before_id;
			}
			throw Error("user cannot be reconciled");
		}
		async function De() {
			let e = {
				...D.value,
				capabilities: { ...D.value.capabilities },
				numeric_limits: { ...D.value.numeric_limits }
			};
			await V(async () => {
				let t = Fc(await be(window.gfsAdminAPI.createGroup(e)), {
					...e,
					status: e.status,
					system_key: null,
					policy_version: 1
				});
				m.value = [t, ...m.value.filter((e) => e.id !== t.id)], ne.value[t.id] = F(t), D.value = re();
			});
		}
		async function Oe(e) {
			let t = F({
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
			await V(async () => xe(Fc(await be(window.gfsAdminAPI.replaceGroup(e.id, {
				expected_policy_version: e.policy_version,
				...t
			})), n)), async () => xe(Fc(await be(window.gfsAdminAPI.getGroup(e.id)), n)));
		}
		async function ke(e) {
			if (e.system_key || l.value || !window.confirm(t.value === "en" ? `Delete ${e.name}?` : `确定删除 ${e.name}？`)) return;
			let n = () => {
				m.value = m.value.filter((t) => t.id !== e.id);
			}, r = A;
			await V(async () => {
				Rc(await be(window.gfsAdminAPI.deleteGroup(e.id)), e.id), n();
			}, async () => {
				try {
					await be(window.gfsAdminAPI.getGroup(e.id));
				} catch (e) {
					if (r === A && ae(e) === "not_found") {
						n();
						return;
					}
					throw e;
				}
				throw Error("group still exists");
			});
		}
		async function Ae() {
			let e = {
				username: O.value.username,
				password: O.value.password,
				group_id: Number(O.value.group_id)
			};
			O.value.password = "", await V(async () => {
				let t = Ic(await be(window.gfsAdminAPI.createUser(e)), {
					username: e.username,
					role: "user",
					status: "active",
					group: { id: e.group_id }
				});
				h.value = [t, ...h.value.filter((e) => e.id !== t.id)], O.value = {
					username: "",
					password: "",
					group_id: ""
				};
			}), e.password = "";
		}
		async function je(e) {
			let t = e.status === "active" ? "disabled" : "active", n = {
				id: e.id,
				username: e.username,
				role: e.role,
				status: t,
				group: { id: e.group.id }
			};
			await V(async () => Se(Ic(await be(window.gfsAdminAPI.setUserStatus(e.id, t)), n)), async () => {
				Se(Ic({ user: await Ee(e.id) }, n));
			});
		}
		async function Me(e, t) {
			if (!t || Number(t) === e.group.id) return;
			let n = {
				id: e.id,
				username: e.username,
				role: e.role,
				status: e.status,
				group: { id: Number(t) }
			};
			await V(async () => Se(Ic(await be(window.gfsAdminAPI.setUserGroup(e.id, Number(t))), n)), async () => {
				Se(Ic({ user: await Ee(e.id) }, n));
			});
		}
		async function Ne(e) {
			let t = A;
			g.value = e, _.value = null;
			try {
				let n = Lc(await window.gfsAdminAPI.getOverride(e.id), { user_id: e.id });
				if (t !== A || g.value?.id !== e.id) return;
				k.value = ie(), Pe(n);
			} catch {
				t === A && g.value?.id === e.id && (o.value = !0);
			}
		}
		function Pe(e) {
			g.value?.id === e.user_id && (_.value = e, hc.forEach((t) => {
				k.value.capabilities[t] = e.capabilities[t] === null ? "" : String(e.capabilities[t]);
			}), gc.forEach((t) => {
				k.value.numeric_limits[t] = e.numeric_limits[t] === null ? "" : String(e.numeric_limits[t]);
			}));
		}
		async function Fe() {
			let e = g.value, t = _.value;
			if (!e || !t) return;
			let n = Object.fromEntries(hc.map((e) => [e, k.value.capabilities[e] === "" ? null : k.value.capabilities[e] === "true"])), r = Object.fromEntries(gc.map((e) => [e, k.value.numeric_limits[e] === "" ? null : Number(k.value.numeric_limits[e])]));
			if (Object.values(r).some((e) => e !== null && (!Number.isSafeInteger(e) || e < 0))) {
				I("error", M.value.error);
				return;
			}
			let i = {
				user_id: e.id,
				policy_version: t.policy_version + 1,
				capabilities: n,
				numeric_limits: r
			};
			await V(async () => Pe(Lc(await be(window.gfsAdminAPI.replaceOverride(e.id, {
				expected_policy_version: t.policy_version,
				capabilities: n,
				numeric_limits: r
			})), i)), async () => Pe(Lc(await be(window.gfsAdminAPI.getOverride(e.id)), i)));
		}
		async function Ie() {
			let e = g.value, t = _.value;
			if (!e || !t) return;
			let n = {
				user_id: e.id,
				capabilities: Object.fromEntries(hc.map((e) => [e, null])),
				numeric_limits: Object.fromEntries(gc.map((e) => [e, null]))
			}, r = (e) => {
				let r = Lc(e, n);
				if (r.policy_version <= t.policy_version) throw Error("override version did not advance");
				Pe(r);
			};
			await V(async () => r(await be(window.gfsAdminAPI.clearOverride(e.id))), async () => r(await be(window.gfsAdminAPI.getOverride(e.id))));
		}
		function Le(e) {
			let t = e.detail ?? {};
			n.value = !!t.authenticated, r.value = n.value && t.role === "admin", ce(), r.value && he();
		}
		function Re(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		return Wn(() => {
			window.addEventListener("gfs:session", Le), window.addEventListener("gfs:locale", Re), document.getElementById("app-view")?.hidden === !1 && (n.value = !0, r.value = document.body.dataset.role === "admin", r.value && he());
		}), Gn(() => {
			ce(), window.removeEventListener("gfs:session", Le), window.removeEventListener("gfs:locale", Re);
		}), (e, t) => r.value ? (Y(), X("section", zc, [
			Z("header", Bc, [Z("div", null, [
				Z("p", Vc, z(M.value.sequence), 1),
				Z("h2", Hc, z(M.value.title), 1),
				Z("p", null, z(M.value.description), 1)
			]), Z("button", {
				class: "button button-quiet",
				type: "button",
				disabled: i.value || a.value,
				onClick: he
			}, z(M.value.refresh), 9, Uc)]),
			te.value ? (Y(), X("p", {
				key: 0,
				class: se(["status-line", { error: E.value === "error" }]),
				role: "status"
			}, z(te.value), 3)) : Q("", !0),
			o.value ? (Y(), X("p", Wc, z(M.value.error), 1)) : Q("", !0),
			s.value ? (Y(), X("p", Gc, z(M.value.siteStats) + ": " + z(M.value.error), 1)) : Q("", !0),
			c.value ? (Y(), X("p", Kc, z(M.value.resources) + ": " + z(M.value.error), 1)) : Q("", !0),
			p.value ? (Y(), X("p", qc, z(M.value.indexing) + ": " + z(M.value.error), 1)) : Q("", !0),
			i.value && !h.value.length && !m.value.length ? (Y(), X("p", Jc, z(M.value.loading), 1)) : Q("", !0),
			d.value ? (Y(), X("section", Yc, [Z("h3", Xc, z(M.value.siteStats), 1), Z("div", null, [Z("article", null, [
				Z("span", null, z(M.value.stored), 1),
				Z("strong", null, z(ve(d.value.storage.committed_bytes)), 1),
				Z("small", null, z(d.value.storage.committed_count) + " " + z(M.value.files) + " · " + z(ve(d.value.storage.reserved_bytes)) + " " + z(M.value.pending), 1)
			]), Z("article", null, [
				Z("span", null, z(M.value.transfer), 1),
				Z("strong", null, z(ve(d.value.monthly_egress.committed_bytes)), 1),
				Z("small", null, z(ve(d.value.monthly_egress.reserved_bytes)) + " " + z(M.value.pending), 1)
			])])])) : Q("", !0),
			Z("fieldset", {
				class: "admin-controls",
				disabled: a.value || i.value || l.value
			}, [
				Z("legend", Qc, z(M.value.title), 1),
				f.value ? (Y(), X("section", $c, [
					Z("h3", null, z(M.value.indexing), 1),
					Z("p", el, z(M.value.indexingHint), 1),
					Z("div", tl, [Z("strong", null, z(f.value.enabled ? M.value.active : M.value.disabled), 1), Z("button", {
						class: "button button-secondary",
						type: "button",
						disabled: a.value || i.value || l.value,
						onClick: L
					}, z(f.value.enabled ? M.value.indexingDisable : M.value.indexingEnable), 9, nl)])
				])) : Q("", !0),
				Z("div", rl, [Z("section", il, [Z("h3", null, z(M.value.createUser), 1), Z("form", {
					class: "admin-form",
					onSubmit: Na(Ae, ["prevent"])
				}, [
					Z("label", null, [Z("span", null, z(M.value.username), 1), K(Z("input", {
						"onUpdate:modelValue": t[0] ||= (e) => O.value.username = e,
						required: "",
						maxlength: "191"
					}, null, 512), [[
						$,
						O.value.username,
						void 0,
						{ trim: !0 }
					]])]),
					Z("label", null, [Z("span", null, z(M.value.password), 1), K(Z("input", {
						"onUpdate:modelValue": t[1] ||= (e) => O.value.password = e,
						type: "password",
						required: "",
						autocomplete: "new-password"
					}, null, 512), [[$, O.value.password]])]),
					Z("label", null, [Z("span", null, z(M.value.group), 1), K(Z("select", {
						"onUpdate:modelValue": t[2] ||= (e) => O.value.group_id = e,
						required: ""
					}, [Z("option", al, z(M.value.group), 1), (Y(!0), X(J, null, q(m.value, (e) => (Y(), X("option", {
						key: e.id,
						value: String(e.id)
					}, z(e.name), 9, ol))), 128))], 512), [[Ea, O.value.group_id]])]),
					Z("button", {
						class: "button button-primary",
						type: "submit",
						disabled: a.value || i.value
					}, z(M.value.create), 9, sl)
				], 32)]), Z("section", cl, [Z("h3", null, z(M.value.newGroup), 1), Z("form", {
					class: "admin-form",
					onSubmit: Na(De, ["prevent"])
				}, [
					Z("label", null, [Z("span", null, z(M.value.name), 1), K(Z("input", {
						"onUpdate:modelValue": t[3] ||= (e) => D.value.name = e,
						required: "",
						maxlength: "255"
					}, null, 512), [[
						$,
						D.value.name,
						void 0,
						{ trim: !0 }
					]])]),
					Z("label", null, [Z("span", null, z(M.value.status), 1), K(Z("select", { "onUpdate:modelValue": t[4] ||= (e) => D.value.status = e }, [Z("option", ll, z(M.value.active), 1), Z("option", ul, z(M.value.disabled), 1)], 512), [[Ea, D.value.status]])]),
					Z("div", dl, [(Y(!0), X(J, null, q(Rt(hc), (e) => (Y(), X("label", { key: e }, [K(Z("input", {
						"onUpdate:modelValue": (t) => D.value.capabilities[e] = t,
						type: "checkbox"
					}, null, 8, fl), [[wa, D.value.capabilities[e]]]), Z("span", null, z(N.value[e]), 1)]))), 128))]),
					Z("div", pl, [(Y(!0), X(J, null, q(Rt(gc), (e) => (Y(), X("label", { key: e }, [Z("span", null, z(P.value[e]), 1), K(Z("input", {
						"onUpdate:modelValue": (t) => D.value.numeric_limits[e] = t,
						type: "number",
						min: "0"
					}, null, 8, ml), [[
						$,
						D.value.numeric_limits[e],
						void 0,
						{ number: !0 }
					]])]))), 128))]),
					Z("button", {
						class: "button button-primary",
						type: "submit",
						disabled: a.value || i.value
					}, z(M.value.create), 9, hl)
				], 32)])]),
				Z("section", gl, [
					Z("div", _l, [Z("h3", null, z(M.value.groups), 1), Z("span", null, z(m.value.length), 1)]),
					!m.value.length && !i.value ? (Y(), X("p", vl, z(M.value.empty), 1)) : Q("", !0),
					Z("ul", yl, [(Y(!0), X(J, null, q(m.value, (e) => (Y(), X("li", { key: e.id }, [Z("form", {
						class: "admin-group-row",
						onSubmit: Na((t) => Oe(e), ["prevent"])
					}, [
						Z("div", xl, [Z("strong", null, z(e.name), 1), Z("small", null, "#" + z(e.id) + " · " + z(e.system_key || M.value.policy), 1)]),
						Z("div", Sl, [Z("label", null, [Z("span", null, z(M.value.name), 1), K(Z("input", {
							"onUpdate:modelValue": (t) => R(e).name = t,
							required: "",
							maxlength: "255"
						}, null, 8, Cl), [[
							$,
							R(e).name,
							void 0,
							{ trim: !0 }
						]])]), Z("label", null, [Z("span", null, z(M.value.status), 1), K(Z("select", { "onUpdate:modelValue": (t) => R(e).status = t }, [Z("option", Tl, z(M.value.active), 1), Z("option", El, z(M.value.disabled), 1)], 8, wl), [[Ea, R(e).status]])])]),
						Z("div", Dl, [(Y(!0), X(J, null, q(Rt(hc), (t) => (Y(), X("label", { key: t }, [K(Z("input", {
							"onUpdate:modelValue": (n) => R(e).capabilities[t] = n,
							type: "checkbox"
						}, null, 8, Ol), [[wa, R(e).capabilities[t]]]), Z("span", null, z(N.value[t]), 1)]))), 128))]),
						Z("div", kl, [(Y(!0), X(J, null, q(Rt(gc), (t) => (Y(), X("label", { key: t }, [Z("span", null, z(P.value[t]), 1), K(Z("input", {
							"onUpdate:modelValue": (n) => R(e).numeric_limits[t] = n,
							type: "number",
							min: "0"
						}, null, 8, Al), [[
							$,
							R(e).numeric_limits[t],
							void 0,
							{ number: !0 }
						]])]))), 128))]),
						Z("div", jl, [Z("button", {
							class: "button button-secondary",
							type: "submit",
							disabled: a.value || i.value
						}, z(M.value.save), 9, Ml), e.system_key ? (Y(), X("span", Pl, z(M.value.system), 1)) : (Y(), X("button", {
							key: 0,
							class: "button button-quiet",
							type: "button",
							disabled: a.value || i.value,
							onClick: (t) => ke(e)
						}, z(M.value.delete), 9, Nl))])
					], 40, bl)]))), 128))]),
					C.value ? (Y(), X("button", {
						key: 1,
						class: "button button-secondary",
						type: "button",
						disabled: a.value || i.value,
						onClick: ge
					}, z(M.value.more), 9, Fl)) : Q("", !0)
				]),
				Z("section", Il, [
					Z("div", Ll, [Z("h3", null, z(M.value.resources), 1), Z("span", null, z(v.value.length), 1)]),
					!v.value.length && !i.value ? (Y(), X("p", Rl, z(M.value.empty), 1)) : Q("", !0),
					Z("ul", zl, [(Y(!0), X(J, null, q(v.value, (e) => (Y(), X("li", {
						key: e.resource.id,
						class: "admin-resource-row",
						"data-resource-id": e.resource.id
					}, [
						Z("div", Vl, [Z("strong", null, z(e.resource.name), 1), Z("small", null, "#" + z(e.resource.id) + " · " + z(e.resource.type) + " · owner #" + z(e.owner_user_id), 1)]),
						Z("div", Hl, [
							Z("span", null, z(e.resource.title || e.resource.description || "—"), 1),
							Z("span", null, z(ve(e.resource.size_bytes)), 1),
							Z("span", null, z(e.resource.state === "active" ? M.value.active : M.value.recycled), 1),
							e.publication_state.active_block ? (Y(), X("span", Ul, z(M.value.blocked) + ": " + z(e.publication_state.active_block.reason), 1)) : e.publication_state.publication ? (Y(), X("span", Wl, z(e.publication_state.publication.state === "active" ? M.value.publication : e.publication_state.publication.state === "hidden" ? M.value.hidden : M.value.unpublished), 1)) : (Y(), X("span", Gl, z(M.value.noPublication), 1))
						]),
						e.publication_state.publication ? (Y(), X("small", Kl, "Publication #" + z(e.publication_state.publication.id) + " · " + z(e.publication_state.publication.publisher) + " · " + z(e.publication_state.publication.public_id), 1)) : Q("", !0),
						Z("div", ql, [Z("button", {
							class: "button button-quiet",
							type: "button",
							"data-govern": "read",
							onClick: (t) => H(e)
						}, z(M.value.recheck), 9, Jl), e.publication_state.active_block ? (Y(), X(J, { key: 0 }, [Z("button", {
							class: "button button-secondary",
							type: "button",
							"data-govern": "clear",
							onClick: (t) => U(e, "clear")
						}, z(M.value.clearBlock), 9, Yl), e.resource.state === "active" ? (Y(), X("button", {
							key: 0,
							class: "button button-secondary",
							type: "button",
							"data-govern": "clear-publish",
							onClick: (t) => U(e, "clear-publish")
						}, z(M.value.clearPublish), 9, Xl)) : Q("", !0)], 64)) : e.resource.state === "active" ? (Y(), X(J, { key: 1 }, [e.publication_state.publication ? (Y(), X(J, { key: 1 }, [
							e.publication_state.publication.state === "active" ? (Y(), X("button", {
								key: 0,
								class: "button button-secondary",
								type: "button",
								"data-govern": "hide",
								onClick: (t) => U(e, "hide")
							}, z(M.value.hide), 9, Ql)) : Q("", !0),
							e.publication_state.publication.state === "hidden" ? (Y(), X("button", {
								key: 1,
								class: "button button-secondary",
								type: "button",
								"data-govern": "unhide",
								onClick: (t) => U(e, "unhide")
							}, z(M.value.unhide), 9, $l)) : Q("", !0),
							e.publication_state.publication.state === "hidden" ? Q("", !0) : (Y(), X("button", {
								key: 2,
								class: "button button-secondary",
								type: "button",
								"data-govern": "rotate",
								onClick: (t) => U(e, "rotate")
							}, z(M.value.rotate), 9, eu)),
							Z("form", {
								class: "admin-revoke",
								onSubmit: Na((t) => U(e, "revoke"), ["prevent"])
							}, [Z("label", null, [Z("span", null, z(M.value.reason), 1), K(Z("input", {
								"onUpdate:modelValue": (t) => x.value[e.resource.id] = t,
								required: "",
								maxlength: "2048"
							}, null, 8, nu), [[$, x.value[e.resource.id]]])]), Z("button", ru, z(M.value.revoke), 1)], 40, tu)
						], 64)) : (Y(), X("button", {
							key: 0,
							class: "button button-secondary",
							type: "button",
							"data-govern": "publish",
							onClick: (t) => U(e, "publish")
						}, z(M.value.publish), 9, Zl))], 64)) : Q("", !0)])
					], 8, Bl))), 128))]),
					y.value ? (Y(), X("button", {
						key: 1,
						class: "button button-secondary",
						type: "button",
						disabled: a.value || i.value,
						onClick: pe
					}, z(M.value.more), 9, iu)) : Q("", !0)
				]),
				Z("section", au, [
					Z("div", ou, [Z("h3", null, z(M.value.users), 1), Z("span", null, z(h.value.length), 1)]),
					!h.value.length && !i.value ? (Y(), X("p", su, z(M.value.empty), 1)) : Q("", !0),
					Z("ul", cu, [(Y(!0), X(J, null, q(h.value, (e) => (Y(), X("li", {
						key: e.id,
						class: "admin-user-row"
					}, [Z("div", lu, [Z("strong", null, z(e.username), 1), Z("small", null, "#" + z(e.id) + " · " + z(e.role) + " · " + z(e.status === "active" ? M.value.active : M.value.disabled), 1)]), Z("div", uu, [
						Z("label", null, [Z("span", null, z(M.value.group), 1), Z("select", {
							value: String(e.group.id),
							disabled: a.value || i.value,
							onChange: (t) => Me(e, t.target.value)
						}, [(Y(!0), X(J, null, q(m.value, (e) => (Y(), X("option", {
							key: e.id,
							value: String(e.id)
						}, z(e.name), 9, fu))), 128))], 40, du)]),
						Z("button", {
							class: "button button-quiet",
							type: "button",
							disabled: a.value || i.value,
							onClick: (t) => je(e)
						}, z(e.status === "active" ? M.value.disable : M.value.enable), 9, pu),
						Z("button", {
							class: "button button-secondary",
							type: "button",
							disabled: a.value || i.value,
							onClick: (t) => Ne(e)
						}, z(M.value.override), 9, mu)
					])]))), 128))]),
					w.value ? (Y(), X("button", {
						key: 1,
						class: "button button-secondary",
						type: "button",
						disabled: a.value || i.value,
						onClick: _e
					}, z(M.value.more), 9, hu)) : Q("", !0)
				]),
				g.value && _.value ? (Y(), X("section", gu, [
					Z("div", _u, [Z("h3", null, z(M.value.override) + ": " + z(g.value.username), 1), Z("span", null, "v" + z(_.value.policy_version), 1)]),
					Z("p", vu, z(M.value.chooseUser), 1),
					Z("div", yu, [(Y(!0), X(J, null, q(Rt(hc), (e) => (Y(), X("label", { key: e }, [Z("span", null, z(N.value[e]), 1), K(Z("select", { "onUpdate:modelValue": (t) => k.value.capabilities[e] = t }, [
						Z("option", xu, z(M.value.inherit), 1),
						Z("option", Su, z(M.value.active), 1),
						Z("option", Cu, z(M.value.disabled), 1)
					], 8, bu), [[Ea, k.value.capabilities[e]]])]))), 128))]),
					Z("div", wu, [(Y(!0), X(J, null, q(Rt(gc), (e) => (Y(), X("label", { key: e }, [Z("span", null, z(P.value[e]), 1), K(Z("input", {
						"onUpdate:modelValue": (t) => k.value.numeric_limits[e] = t,
						type: "number",
						min: "0",
						placeholder: M.value.inherit
					}, null, 8, Tu), [[$, k.value.numeric_limits[e]]])]))), 128))]),
					Z("div", Eu, [Z("button", {
						class: "button button-primary",
						type: "button",
						disabled: a.value || i.value,
						onClick: Fe
					}, z(M.value.saveOverride), 9, Du), Z("button", {
						class: "button button-quiet",
						type: "button",
						disabled: a.value || i.value,
						onClick: Ie
					}, z(M.value.clearOverride), 9, Ou)])
				])) : Q("", !0)
			], 8, Zc)
		])) : Q("", !0);
	}
}), Au = {
	class: "library-panel",
	"aria-labelledby": "library-title"
}, ju = { class: "library-heading" }, Mu = { class: "sequence" }, Nu = { id: "library-title" }, Pu = ["disabled"], Fu = ["role"], Iu = {
	key: 1,
	class: "status-line",
	role: "status"
}, Lu = { class: "library-current" }, Ru = ["aria-label"], zu = ["disabled"], Bu = ["disabled", "onClick"], Vu = ["disabled"], Hu = { class: "library-folders" }, Uu = {
	key: 0,
	class: "library-empty"
}, Wu = { class: "folder-grid" }, Gu = ["disabled", "onClick"], Ku = ["disabled"], qu = ["value"], Ju = ["disabled"], Yu = ["disabled"], Xu = { value: "" }, Zu = { value: "image" }, Qu = { value: "file" }, $u = { value: "text" }, ed = { value: null }, td = ["value"], nd = { value: "" }, rd = { value: "public" }, id = { value: "private" }, ad = ["disabled"], od = ["disabled"], sd = {
	class: "tag-manager",
	"aria-labelledby": "tag-manager-title"
}, cd = { id: "tag-manager-title" }, ld = ["aria-label"], ud = ["disabled"], dd = {
	key: 0,
	class: "library-empty"
}, fd = ["aria-label"], pd = ["disabled", "onClick"], md = ["disabled", "onClick"], hd = ["disabled", "onClick"], gd = {
	class: "library-resources",
	"aria-labelledby": "resource-list-title"
}, _d = { id: "resource-list-title" }, vd = ["aria-label"], yd = [
	"aria-pressed",
	"disabled",
	"onClick"
], bd = {
	key: 0,
	class: "library-empty"
}, xd = { class: "resource-selection" }, Sd = ["disabled"], Cd = ["disabled"], wd = { role: "status" }, Td = ["disabled"], Ed = ["value"], Dd = { key: 0 }, Od = ["disabled"], kd = ["value"], Ad = { key: 1 }, jd = ["value", "disabled"], Md = {
	key: 2,
	class: "batch-confirmation",
	role: "alert"
}, Nd = ["disabled"], Pd = {
	key: 2,
	class: "batch-results",
	"aria-live": "polite"
}, Fd = ["data-state"], Id = { key: 0 }, Ld = {
	key: 3,
	class: "status-line",
	role: "status"
}, Rd = {
	key: 4,
	class: "status-line error",
	role: "alert"
}, zd = {
	key: 5,
	class: "library-empty"
}, Bd = { class: "resource-checkbox" }, Vd = [
	"checked",
	"disabled",
	"onChange"
], Hd = ["onSubmit"], Ud = ["onUpdate:modelValue"], Wd = ["onUpdate:modelValue"], Gd = { class: "wide" }, Kd = ["onUpdate:modelValue"], qd = ["onUpdate:modelValue"], Jd = ["value"], Yd = { class: "wide" }, Xd = ["onUpdate:modelValue", "value"], Zd = { class: "wide resource-actions" }, Qd = ["disabled"], $d = ["onClick"], ef = { class: "resource-identity" }, tf = { key: 0 }, nf = { class: "resource-facts" }, rf = { class: "resource-actions" }, af = ["href", "download"], of = ["onClick"], sf = ["disabled", "onClick"], cf = ["disabled", "onClick"], lf = ["disabled"], uf = {
	key: 0,
	class: "publication-manager",
	"aria-labelledby": "publication-manager-title"
}, df = { id: "publication-manager-title" }, ff = { class: "publication-targets" }, pf = [
	"aria-pressed",
	"disabled",
	"onClick"
], mf = {
	key: 0,
	class: "status-line",
	role: "status"
}, hf = {
	key: 0,
	class: "publication-block",
	role: "status"
}, gf = ["datetime"], _f = {
	key: 1,
	class: "publication-state"
}, vf = {
	key: 0,
	class: "publication-links"
}, yf = ["href"], bf = ["href"], xf = { class: "publication-actions" }, Sf = ["disabled"], Cf = ["disabled"], wf = ["disabled"], Tf = {
	key: 2,
	class: "publication-private"
}, Ef = ["disabled"], Df = /* @__PURE__ */ Pn({
	__name: "LibraryPanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G("list"), o = [
			"list",
			"card",
			"gallery"
		], s = /* @__PURE__ */ G(!1), c = /* @__PURE__ */ G(null), l = /* @__PURE__ */ G([]), u = /* @__PURE__ */ G([]), d = /* @__PURE__ */ G([]), f = /* @__PURE__ */ G([]), p = /* @__PURE__ */ G([]), m = /* @__PURE__ */ G(null), h = /* @__PURE__ */ G(!1), g = /* @__PURE__ */ G(""), _ = /* @__PURE__ */ G(""), v = /* @__PURE__ */ G(null), y = /* @__PURE__ */ G(""), b = /* @__PURE__ */ G(""), x = /* @__PURE__ */ G(""), S = /* @__PURE__ */ G(""), C = /* @__PURE__ */ G(""), w = /* @__PURE__ */ G(""), ee = /* @__PURE__ */ G(""), T = /* @__PURE__ */ G(null), te = /* @__PURE__ */ G(""), E = /* @__PURE__ */ G(null), ne = /* @__PURE__ */ G(""), D = /* @__PURE__ */ G(null), O = /* @__PURE__ */ G(null), k = /* @__PURE__ */ G(null), A = /* @__PURE__ */ G([]), j = /* @__PURE__ */ G([]), M = /* @__PURE__ */ G([]), N = /* @__PURE__ */ G(null), P = /* @__PURE__ */ G(null), re = /* @__PURE__ */ G(!1), ie = /* @__PURE__ */ G([]), F = /* @__PURE__ */ wt(/* @__PURE__ */ new Map()), I = /* @__PURE__ */ G([]), ae = /* @__PURE__ */ G("move"), oe = /* @__PURE__ */ G(null), ce = /* @__PURE__ */ G([]), le = /* @__PURE__ */ G(!1), ue = /* @__PURE__ */ G([]), de = /* @__PURE__ */ G([]), L = 0, R = 0, fe = 0, pe = 0, me = !1, he = !1, ge = {}, _e = /* @__PURE__ */ G(!1), ve = /* @__PURE__ */ G(""), B = ji(() => l.value.at(-1) ?? c.value), ye = ji(() => p.value.filter((e) => I.value.includes(e.id))), be = ji(() => ye.value.length > 0 && ye.value.length <= 100 && !ye.value.some((e) => A.value.includes(e.id)) && (ae.value === "recycle" || ae.value === "move" ? ae.value === "recycle" || oe.value !== null : ce.value.length > 0 && ce.value.length <= 100)), V = ji(() => t.value === "en" ? {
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
		function xe(e, t) {
			let n = e;
			for (let [e, r] of Object.entries(t)) n = n.replaceAll(`{${e}}`, String(r));
			return n;
		}
		function Se(e) {
			return e < 1024 ? `${e} B` : e < 1048576 ? `${(e / 1024).toFixed(1)} KiB` : e < 1073741824 ? `${(e / 1048576).toFixed(1)} MiB` : `${(e / 1073741824).toFixed(1)} GiB`;
		}
		function Ce(e) {
			return typeof e == "object" && e && "status" in e && Number.isInteger(e.status) ? Number(e.status) : 0;
		}
		function we(e) {
			return typeof e == "object" && e && "code" in e && typeof e.code == "string" ? e.code : "";
		}
		function Te(e) {
			return we(e) !== "resource_mutation_busy" && ([
				0,
				502,
				503,
				504
			].includes(Ce(e)) || we(e) === "response_contract_mismatch");
		}
		function H(e, t = "") {
			S.value = e, C.value = t;
		}
		function U(e) {
			s.value = e, window.dispatchEvent(new CustomEvent("gfs:library-busy", { detail: { busy: e } }));
		}
		function Ee(e) {
			let t = new Map(d.value.map((e) => [e.id, e]));
			for (let n of e) t.set(n.id, n);
			d.value = [...t.values()];
		}
		function De() {
			B.value && window.dispatchEvent(new CustomEvent("gfs:library-context", { detail: {
				folderID: B.value.id,
				folders: d.value,
				tags: f.value
			} }));
		}
		async function Oe(e = !1, t = a.value) {
			if (!n.value || !B.value || i.value) return !1;
			let r = L, o = ++R, s = e ? {
				...ge,
				cursor: m.value ?? void 0
			} : {
				folderID: B.value.id,
				query: g.value || void 0,
				tagID: v.value ?? void 0,
				type: t === "gallery" ? "image" : _.value || void 0,
				createdFrom: y.value || void 0,
				createdTo: b.value || void 0,
				publication: x.value || void 0
			}, c;
			try {
				c = mc(s);
			} catch {
				return ve.value = "invalidFilters", !1;
			}
			ve.value = "", i.value = !0, e || (a.value = t, t === "gallery" && (_.value = "image", p.value = []), et(), m.value = null, h.value = !1, _e.value = !1);
			try {
				let t = sc(await window.gfsLibraryAPI.listResources(c), "active");
				if (!n.value || r !== L || o !== R) return !1;
				if (e) {
					let e = new Set(p.value.map((e) => e.id));
					if (t.resources.some((t) => e.has(t.id))) throw Error("duplicate Resource page");
					p.value = [...p.value, ...t.resources];
				} else p.value = t.resources, N.value && (N.value = t.resources.find((e) => e.id === N.value?.id) ?? null, N.value || (pe++, P.value = null, re.value = !1));
				return m.value = t.next_cursor, h.value = t.has_more, e || (ge = s, _e.value = s.type === "image"), window.dispatchEvent(new Event("gfs:resources-changed")), !0;
			} catch {
				return r === L && o === R && (ve.value = "failed"), !1;
			} finally {
				r === L && o === R && (i.value = !1);
			}
		}
		function ke(e) {
			if (!(r.value || i.value || s.value)) {
				if (e === "gallery" && !_e.value) return void Oe(!1, e);
				a.value = e, e === "gallery" && (_.value = "image");
			}
		}
		function Ae() {
			s.value || i.value || r.value || (g.value = "", _.value = "", v.value = null, y.value = "", b.value = "", x.value = "", a.value === "gallery" && (a.value = "list"), Oe());
		}
		async function je(e, t) {
			if (!n.value) return !1;
			et();
			let a = L, o = ++fe;
			R++, i.value = !1, r.value = !0, H("", "");
			try {
				let [r, i] = await Promise.all([window.gfsLibraryAPI.listFolders(e.id).then((t) => uc(t, e.id)), window.gfsLibraryAPI.listTags().then(fc)]);
				return !n.value || a !== L || o !== fe || (l.value = t, u.value = r, f.value = i, p.value = [], pe++, N.value = null, P.value = null, re.value = !1, m.value = null, h.value = !1, ee.value = e.name ?? "", T.value = e.parent_id, Ee([
					e,
					...t,
					...r
				]), De(), !await Oe(!1)) ? !1 : (me = !1, he = !1, A.value = [...de.value], j.value = [], M.value = [], !0);
			} catch {
				return a === L && o === fe && H("error", V.value.failed), !1;
			} finally {
				a === L && o === fe && (r.value = !1);
			}
		}
		async function Me() {
			let e = L;
			r.value = !0, H("", "");
			try {
				let t = lc(await window.gfsLibraryAPI.root());
				if (!n.value || e !== L) return;
				c.value = t, d.value = [t], l.value = [], await je(t, []);
			} catch {
				n.value && e === L && H("error", V.value.failed);
			} finally {
				e === L && (r.value = !1);
			}
		}
		async function Ne(e) {
			await je(e, [...l.value, e]);
		}
		async function Pe(e) {
			let t = e < 0 ? c.value : l.value[e];
			t && await je(t, e < 0 ? [] : l.value.slice(0, e + 1));
		}
		async function Fe() {
			if (!B.value || s.value || me) return;
			let e = L;
			U(!0);
			try {
				let t = cc(await window.gfsLibraryAPI.createFolder({
					name: w.value,
					parent_id: B.value.id
				}));
				if (!n.value || e !== L) return;
				w.value = "", Ee([t]), await je(B.value, [...l.value]), H("success", V.value.created);
			} catch (t) {
				if (!n.value || e !== L) return;
				Te(t) ? (me = !0, H("uncertain", V.value.uncertain)) : H("error", V.value.failed);
			} finally {
				e === L && U(!1);
			}
		}
		async function Ie() {
			if (!B.value || B.value.parent_id === null || T.value === null || s.value || M.value.includes(B.value.id)) return;
			let e = B.value, t = {
				name: ee.value,
				parent_id: T.value
			}, r = L;
			U(!0);
			try {
				if (cc(await window.gfsLibraryAPI.replaceFolder(e.id, t), e.id), !n.value || r !== L) return;
				ee.value = "", await Me(), H("success", V.value.saved);
			} catch (i) {
				if (!n.value || r !== L) return;
				if (Te(i)) {
					try {
						let n = cc(await window.gfsLibraryAPI.getFolder(e.id), e.id);
						if (n.name === t.name && n.parent_id === t.parent_id) {
							await Me(), H("success", V.value.saved);
							return;
						}
					} catch {}
					M.value = [.../* @__PURE__ */ new Set([...M.value, e.id])], H("uncertain", V.value.uncertain);
				} else H("error", V.value.failed);
			} finally {
				r === L && U(!1);
			}
		}
		async function Le() {
			if (s.value || he) return;
			let e = L;
			U(!0);
			try {
				let t = dc(await window.gfsLibraryAPI.createTag({ name: te.value }));
				if (!n.value || e !== L) return;
				te.value = "", f.value = [...f.value, t], De(), H("success", V.value.created);
			} catch (t) {
				if (!n.value || e !== L) return;
				Te(t) ? (he = !0, H("uncertain", V.value.uncertain)) : H("error", V.value.failed);
			} finally {
				e === L && U(!1);
			}
		}
		function Re(e) {
			E.value = e.id, ne.value = e.name, D.value = null;
		}
		async function ze(e) {
			if (s.value || j.value.includes(e.id)) return;
			let t = ne.value, r = L;
			U(!0);
			try {
				let i = dc(await window.gfsLibraryAPI.replaceTag(e.id, { name: t }), e.id);
				if (!n.value || r !== L) return;
				E.value = null, f.value = f.value.map((t) => t.id === e.id ? i : t), De(), await Oe(!1), H("success", V.value.saved);
			} catch (i) {
				if (!n.value || r !== L) return;
				if (Te(i)) {
					try {
						if (dc(await window.gfsLibraryAPI.getTag(e.id), e.id).name === t) {
							E.value = null, f.value = fc(await window.gfsLibraryAPI.listTags()), De(), H("success", V.value.saved);
							return;
						}
					} catch {}
					j.value = [.../* @__PURE__ */ new Set([...j.value, e.id])], H("uncertain", V.value.uncertain);
				} else H("error", V.value.failed);
			} finally {
				r === L && U(!1);
			}
		}
		async function Be(e) {
			if (D.value !== e.id) {
				D.value = e.id;
				return;
			}
			D.value = null;
			let t = L;
			j.value = [.../* @__PURE__ */ new Set([...j.value, e.id])], U(!0);
			let r = () => {
				j.value = j.value.filter((t) => t !== e.id);
				for (let t of F.values()) t.tag_ids = t.tag_ids.filter((t) => t !== e.id);
				v.value === e.id && (v.value = null), f.value = f.value.filter((t) => t.id !== e.id), De();
			};
			try {
				if (pc(await window.gfsLibraryAPI.deleteTag(e.id), e.id), !n.value || t !== L) return;
				r(), await Oe(!1), H("success", V.value.removed);
			} catch (i) {
				if (!n.value || t !== L) return;
				if (Ce(i) === 404 || we(i) === "not_found") {
					r(), await Oe(!1), H("success", V.value.removed);
					return;
				}
				if (Te(i)) {
					try {
						await window.gfsLibraryAPI.getTag(e.id);
					} catch (e) {
						if (Ce(e) === 404 || we(e) === "not_found") {
							r(), await Oe(!1), H("success", V.value.removed);
							return;
						}
					}
					H("uncertain", V.value.uncertain);
				} else j.value = j.value.filter((t) => t !== e.id), H("error", V.value.failed);
			} finally {
				t === L && U(!1);
			}
		}
		function Ve(e) {
			O.value = e.id, k.value = null, F.set(e.id, {
				folder_id: e.folder_id,
				name: e.name,
				title: e.title,
				description: e.description,
				tag_ids: [...e.tag_ids]
			});
		}
		function He(e) {
			return window.gfsLibraryAPI.downloadURL(e);
		}
		function Ue(e) {
			window.gfsLibraryAPI.openShares(e);
		}
		function We() {
			B.value && window.gfsLibraryAPI.openFolderShares(B.value);
		}
		async function Ge(e) {
			if (s.value) return;
			let t = L, r = ++pe;
			N.value = e, P.value = null, re.value = !0;
			try {
				let i = so(await window.gfsLibraryAPI.getPublication(e.id), e.id);
				if (!n.value || t !== L || r !== pe || N.value?.id !== e.id) return;
				P.value = i, ie.value = ie.value.filter((t) => t !== e.id);
			} catch {
				n.value && t === L && r === pe && N.value?.id === e.id && H("error", V.value.failed);
			} finally {
				t === L && r === pe && N.value?.id === e.id && (re.value = !1);
			}
		}
		function Ke(e, t, n) {
			let r = t.publication, i = n.publication;
			if (e === "publish") return r === null && t.active_block === null && i?.state === "active" && i.view_count === 0 && i.download_count === 0 && n.active_block === null;
			if (!r || !i || i.id !== r.id) return !1;
			let a = i.public_id === r.public_id && i.publisher === r.publisher && i.view_count >= r.view_count && i.download_count >= r.download_count && i.published_at === r.published_at;
			return e === "unpublish" ? r.state === "active" && i.state === "unpublished" && a : e === "republish" ? r.state === "unpublished" && i.state === "active" && a : (r.state === "active" || r.state === "unpublished") && i.public_id !== r.public_id && i.state === r.state && i.publisher === r.publisher && i.view_count >= r.view_count && i.download_count >= r.download_count && i.published_at === r.published_at;
		}
		function qe(e) {
			return e === "active" ? V.value.active : e === "unpublished" ? V.value.unpublished : V.value.hidden;
		}
		function Je() {
			let e = P.value?.publication;
			if (!e || !N.value) return "";
			let t = N.value.name;
			return `/u/${e.public_id}/${t === "." || t === ".." ? "file" : encodeURIComponent(t)}`;
		}
		function Ye(e) {
			p.value = p.value.filter((t) => t.id !== e), I.value.includes(e) && (I.value = I.value.filter((t) => t !== e), le.value = !1), k.value === e && (k.value = null), N.value?.id === e && (pe++, N.value = null, P.value = null, re.value = !1);
		}
		function Xe(e) {
			let t = e.publication?.state === "active" ? "public" : "private";
			ge.publication && ge.publication !== t ? Ye(e.resource_id) : P.value = e;
		}
		async function Ze(e) {
			let t = N.value, r = P.value;
			if (!t || !r || s.value || ie.value.includes(t.id)) return;
			let i = L, a = r.publication?.id;
			U(!0);
			try {
				let o = e === "publish" ? await window.gfsLibraryAPI.publish(t.id) : e === "unpublish" && a ? await window.gfsLibraryAPI.unpublish(a) : e === "republish" && a ? await window.gfsLibraryAPI.republish(a) : e === "rotate" && a ? await window.gfsLibraryAPI.rotatePublication(a) : null;
				if (o === null) throw Error("invalid Publication action");
				let s;
				try {
					s = so(o, t.id);
				} catch {
					throw {
						status: 200,
						code: "response_contract_mismatch"
					};
				}
				if (!Ke(e, r, s)) throw {
					status: 200,
					code: "response_contract_mismatch"
				};
				if (!n.value || i !== L || N.value?.id !== t.id) return;
				Xe(s), H("success", V.value.publicationSaved);
			} catch (a) {
				if (!n.value || i !== L || N.value?.id !== t.id) return;
				if (Te(a) || Ce(a) === 500) {
					try {
						let a = so(await window.gfsLibraryAPI.getPublication(t.id), t.id);
						if (!n.value || i !== L || N.value?.id !== t.id) return;
						if (Xe(a), Ke(e, r, a)) {
							H("success", V.value.publicationSaved);
							return;
						}
					} catch {}
					if (!n.value || i !== L) return;
					ie.value = [.../* @__PURE__ */ new Set([...ie.value, t.id])], H("uncertain", V.value.uncertain);
				} else {
					if (Ce(a) === 409) {
						try {
							let e = so(await window.gfsLibraryAPI.getPublication(t.id), t.id);
							n.value && i === L && N.value?.id === t.id && Xe(e);
						} catch {}
						if (!n.value || i !== L) return;
					}
					H("error", V.value.failed);
				}
			} finally {
				i === L && U(!1);
			}
		}
		async function Qe(e) {
			let t = F.get(e.id);
			if (!t || s.value || A.value.includes(e.id)) return;
			let r = {
				...t,
				tag_ids: [...t.tag_ids].sort((e, t) => e - t)
			}, i = L;
			U(!0);
			try {
				if (oc(await window.gfsLibraryAPI.replaceResource(e.id, r), e.id, "active"), !n.value || i !== L) return;
				O.value = null, F.delete(e.id), await Oe(!1), H("success", V.value.saved);
			} catch (t) {
				if (!n.value || i !== L) return;
				if (Te(t)) {
					try {
						let t = oc(await window.gfsLibraryAPI.getResource(e.id), e.id, "active");
						if (t.folder_id === r.folder_id && t.name === r.name && t.title === r.title && t.description === r.description && t.tag_ids.join() === r.tag_ids.join()) {
							O.value = null, F.delete(e.id), await Oe(!1), H("success", V.value.saved);
							return;
						}
					} catch {}
					A.value = [.../* @__PURE__ */ new Set([...A.value, e.id])], H("uncertain", V.value.uncertain);
				} else H("error", V.value.failed);
			} finally {
				i === L && U(!1);
			}
		}
		async function $e(e) {
			if (s.value || A.value.includes(e.id)) return;
			if (k.value !== e.id) {
				k.value = e.id, O.value = null;
				return;
			}
			k.value = null;
			let t = L, r = () => {
				Ye(e.id), window.dispatchEvent(new Event("gfs:recycle-changed"));
			};
			U(!0);
			try {
				if (await window.gfsLibraryAPI.recycle(e.id), !n.value || t !== L) return;
				r(), window.dispatchEvent(new Event("gfs:resources-changed")), H("success", V.value.recycled);
			} catch (i) {
				if (!n.value || t !== L) return;
				if (Te(i) || Ce(i) === 409) {
					try {
						let i = oc(await window.gfsLibraryAPI.getResource(e.id), e.id);
						if (!n.value || t !== L) return;
						if (i.state === "recycled") {
							r(), H("success", V.value.recycled);
							return;
						}
						A.value = A.value.filter((t) => t !== e.id);
					} catch (i) {
						if (!n.value || t !== L) return;
						if (Ce(i) === 404 || we(i) === "not_found") {
							r(), H("success", V.value.recycled);
							return;
						}
						A.value = [.../* @__PURE__ */ new Set([...A.value, e.id])];
					}
					H("uncertain", V.value.uncertain);
				} else H("error", V.value.failed);
			} finally {
				t === L && U(!1);
			}
		}
		function et() {
			I.value = [], le.value = !1;
		}
		function tt(e, t) {
			s.value || (I.value = t ? [.../* @__PURE__ */ new Set([...I.value, e])] : I.value.filter((t) => t !== e), le.value = !1);
		}
		async function nt() {
			if (!n.value || s.value || r.value || i.value || !be.value) return;
			if (ae.value === "recycle" && !le.value) {
				le.value = !0;
				return;
			}
			let e = [...ye.value], t = ae.value === "recycle" ? { action: "recycle" } : ae.value === "move" ? {
				action: "move",
				folder_id: oe.value
			} : {
				action: ae.value,
				tag_ids: [...ce.value].sort((e, t) => e - t)
			}, a = L;
			le.value = !1, O.value = null, F.clear(), U(!0), ue.value = e.map(({ id: e, name: t }) => ({
				id: e,
				name: t,
				state: "not_run",
				code: ""
			}));
			try {
				if (await Js(e, t, window.gfsLibraryAPI, () => n.value && a === L, (e) => {
					ue.value = e;
				}), !n.value || a !== L) return;
				for (let e of ue.value) e.state === "uncertain" && (de.value = [.../* @__PURE__ */ new Set([...de.value, e.id])], A.value = [.../* @__PURE__ */ new Set([...A.value, e.id])]), e.state === "success" && (I.value = I.value.filter((t) => t !== e.id), t.action === "recycle" || e.resource && e.resource.folder_id !== B.value?.id || e.resource && ge.tagID !== void 0 && !e.resource.tag_ids.includes(ge.tagID) ? p.value = p.value.filter((t) => t.id !== e.id) : e.resource && (p.value = p.value.map((t) => t.id === e.id ? e.resource : t)), N.value?.id === e.id && (pe++, N.value = null, P.value = null, re.value = !1));
				window.dispatchEvent(new Event("gfs:resources-changed")), t.action === "recycle" && window.dispatchEvent(new Event("gfs:recycle-changed")), H(ue.value.some((e) => e.state === "uncertain") ? "uncertain" : ue.value.some((e) => e.state !== "success") ? "error" : "success", V.value.batchFinished);
			} finally {
				a === L && U(!1);
			}
		}
		function rt() {
			L++, R++, fe++, pe++, r.value = !1, i.value = !1, _e.value = !1, ve.value = "", ge = {}, a.value = "list", _.value = "", g.value = "", v.value = null, y.value = "", b.value = "", x.value = "", U(!1), c.value = null, l.value = [], u.value = [], d.value = [], f.value = [], p.value = [], m.value = null, h.value = !1, O.value = null, k.value = null, A.value = [], et(), ue.value = [], de.value = [], ae.value = "move", oe.value = null, ce.value = [], j.value = [], M.value = [], N.value = null, P.value = null, re.value = !1, ie.value = [], F.clear(), me = !1, he = !1, H("", "");
		}
		function it(e) {
			n.value = !!e.detail?.authenticated, rt(), n.value && Me();
		}
		function at(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function ot(e) {
			let t = e.detail;
			!n.value || s.value || !B.value ? t?.reject?.() : je(B.value, [...l.value]).then((e) => e ? t?.resolve?.() : t?.reject?.());
		}
		function st(e) {
			let t = e.detail?.resource;
			t && B.value?.id === t.folder_id && Oe(!1);
		}
		return Wn(() => {
			window.addEventListener("gfs:session", it), window.addEventListener("gfs:locale", at), window.addEventListener("gfs:library-refresh", ot), window.addEventListener("gfs:library-resource-restored", st), document.getElementById("app-view")?.hidden === !1 && (n.value = !0, Me());
		}), Gn(() => {
			rt(), window.removeEventListener("gfs:session", it), window.removeEventListener("gfs:locale", at), window.removeEventListener("gfs:library-refresh", ot), window.removeEventListener("gfs:library-resource-restored", st);
		}), (e, n) => (Y(), X("section", Au, [
			Z("header", ju, [Z("div", null, [
				Z("p", Mu, z(V.value.sequence), 1),
				Z("h2", Nu, z(V.value.title), 1),
				Z("p", null, z(V.value.description), 1)
			]), Z("button", {
				id: "refresh-button",
				class: "button button-quiet",
				type: "button",
				disabled: r.value || s.value || !B.value,
				onClick: n[0] ||= (e) => B.value && je(B.value, [...l.value])
			}, z(V.value.refresh), 9, Pu)]),
			C.value ? (Y(), X("p", {
				key: 0,
				class: se(["status-line", { error: S.value === "error" || S.value === "uncertain" }]),
				role: S.value === "error" ? "alert" : "status"
			}, z(C.value), 11, Fu)) : Q("", !0),
			r.value && !B.value ? (Y(), X("p", Iu, z(V.value.loading), 1)) : B.value ? (Y(), X(J, { key: 2 }, [
				Z("div", Lu, [Z("nav", {
					class: "library-trail",
					"aria-label": V.value.folders
				}, [Z("button", {
					type: "button",
					disabled: s.value,
					onClick: n[1] ||= (e) => Pe(-1)
				}, z(V.value.root), 9, zu), (Y(!0), X(J, null, q(l.value, (e, t) => (Y(), X("button", {
					key: e.id,
					type: "button",
					disabled: s.value,
					onClick: (e) => Pe(t)
				}, z(e.name), 9, Bu))), 128))], 8, Ru), Z("button", {
					class: "button button-secondary",
					type: "button",
					disabled: s.value,
					onClick: We
				}, z(V.value.shareFolder), 9, Vu)]),
				Z("div", Hu, [
					Z("section", null, [
						Z("h3", null, z(V.value.folders), 1),
						u.value.length ? Q("", !0) : (Y(), X("p", Uu, z(V.value.emptyFolders), 1)),
						Z("div", Wu, [(Y(!0), X(J, null, q(u.value, (e) => (Y(), X("button", {
							key: e.id,
							type: "button",
							disabled: s.value,
							onClick: (t) => Ne(e)
						}, [n[26] ||= Z("span", { "aria-hidden": "true" }, "/", -1), Z("strong", null, z(e.name), 1)], 8, Gu))), 128))])
					]),
					Z("form", {
						class: "compact-form",
						onSubmit: Na(Fe, ["prevent"])
					}, [
						Z("strong", null, z(V.value.createFolder), 1),
						Z("label", null, [Z("span", null, z(V.value.folderName), 1), K(Z("input", {
							"onUpdate:modelValue": n[2] ||= (e) => w.value = e,
							required: "",
							maxlength: "255"
						}, null, 512), [[$, w.value]])]),
						Z("button", {
							class: "button button-secondary",
							type: "submit",
							disabled: s.value || Rt(me)
						}, z(V.value.createFolder), 9, Ku)
					], 32),
					B.value.parent_id === null ? Q("", !0) : (Y(), X("form", {
						key: 0,
						class: "compact-form folder-edit-form",
						onSubmit: Na(Ie, ["prevent"])
					}, [
						Z("strong", null, z(V.value.renameMove), 1),
						Z("label", null, [Z("span", null, z(V.value.folderName), 1), K(Z("input", {
							"onUpdate:modelValue": n[3] ||= (e) => ee.value = e,
							required: "",
							maxlength: "255"
						}, null, 512), [[$, ee.value]])]),
						Z("label", null, [Z("span", null, z(V.value.parent), 1), K(Z("select", { "onUpdate:modelValue": n[4] ||= (e) => T.value = e }, [(Y(!0), X(J, null, q(d.value.filter((e) => e.id !== B.value?.id), (e) => (Y(), X("option", {
							key: e.id,
							value: e.id
						}, z(e.name ?? V.value.root), 9, qu))), 128))], 512), [[
							Ea,
							T.value,
							void 0,
							{ number: !0 }
						]])]),
						Z("button", {
							class: "button button-secondary",
							type: "submit",
							disabled: s.value || T.value === null || M.value.includes(B.value.id)
						}, z(V.value.saveFolder), 9, Ju)
					], 32))
				]),
				Z("form", {
					class: "library-filters",
					onSubmit: n[11] ||= Na((e) => !s.value && !r.value && !i.value && Oe(!1), ["prevent"])
				}, [
					Z("label", null, [Z("span", null, z(V.value.search), 1), K(Z("input", {
						"onUpdate:modelValue": n[5] ||= (e) => g.value = e,
						maxlength: "255"
					}, null, 512), [[$, g.value]])]),
					Z("label", null, [Z("span", null, z(V.value.type), 1), K(Z("select", {
						"onUpdate:modelValue": n[6] ||= (e) => _.value = e,
						disabled: a.value === "gallery" || i.value
					}, [
						Z("option", Xu, z(V.value.allTypes), 1),
						Z("option", Zu, z(V.value.image), 1),
						Z("option", Qu, z(V.value.file), 1),
						Z("option", $u, z(V.value.text), 1)
					], 8, Yu), [[Ea, _.value]])]),
					Z("label", null, [Z("span", null, z(V.value.tag), 1), K(Z("select", { "onUpdate:modelValue": n[7] ||= (e) => v.value = e }, [Z("option", ed, z(V.value.allTags), 1), (Y(!0), X(J, null, q(f.value, (e) => (Y(), X("option", {
						key: e.id,
						value: e.id
					}, z(e.name), 9, td))), 128))], 512), [[Ea, v.value]])]),
					Z("label", null, [Z("span", null, z(V.value.from), 1), K(Z("input", {
						"onUpdate:modelValue": n[8] ||= (e) => y.value = e,
						type: "date",
						min: "1970-01-01",
						max: "9998-12-31"
					}, null, 512), [[$, y.value]])]),
					Z("label", null, [Z("span", null, z(V.value.to), 1), K(Z("input", {
						"onUpdate:modelValue": n[9] ||= (e) => b.value = e,
						type: "date",
						min: "1970-01-01",
						max: "9998-12-31"
					}, null, 512), [[$, b.value]])]),
					Z("label", null, [Z("span", null, z(V.value.publicationFilter), 1), K(Z("select", { "onUpdate:modelValue": n[10] ||= (e) => x.value = e }, [
						Z("option", nd, z(V.value.allPublications), 1),
						Z("option", rd, z(V.value.publicOnly), 1),
						Z("option", id, z(V.value.privateOnly), 1)
					], 512), [[Ea, x.value]])]),
					Z("div", null, [Z("button", {
						class: "button button-secondary",
						type: "submit",
						disabled: r.value || i.value || s.value
					}, z(V.value.apply), 9, ad), Z("button", {
						class: "button button-quiet",
						type: "button",
						disabled: r.value || i.value || s.value,
						onClick: Ae
					}, z(V.value.clear), 9, od)])
				], 32),
				Z("section", sd, [
					Z("h3", cd, z(V.value.tagManager), 1),
					Z("form", { onSubmit: Na(Le, ["prevent"]) }, [K(Z("input", {
						"onUpdate:modelValue": n[12] ||= (e) => te.value = e,
						required: "",
						maxlength: "255",
						"aria-label": V.value.tag
					}, null, 8, ld), [[$, te.value]]), Z("button", {
						class: "button button-secondary",
						type: "submit",
						disabled: s.value || Rt(he)
					}, z(V.value.createTag), 9, ud)], 32),
					f.value.length ? Q("", !0) : (Y(), X("p", dd, z(V.value.noTags), 1)),
					Z("ul", null, [(Y(!0), X(J, null, q(f.value, (e) => (Y(), X("li", { key: e.id }, [E.value === e.id ? (Y(), X(J, { key: 0 }, [
						K(Z("input", {
							"onUpdate:modelValue": n[13] ||= (e) => ne.value = e,
							maxlength: "255",
							"aria-label": `${V.value.rename}: ${e.name}`
						}, null, 8, fd), [[$, ne.value]]),
						Z("button", {
							class: "button button-secondary",
							type: "button",
							disabled: s.value,
							onClick: (t) => ze(e)
						}, z(V.value.save), 9, pd),
						Z("button", {
							class: "button button-quiet",
							type: "button",
							onClick: n[14] ||= (e) => E.value = null
						}, z(V.value.cancel), 1)
					], 64)) : (Y(), X(J, { key: 1 }, [
						Z("span", null, z(e.name), 1),
						Z("button", {
							class: "button button-quiet",
							type: "button",
							disabled: s.value || j.value.includes(e.id),
							onClick: (t) => Re(e)
						}, z(V.value.rename), 9, md),
						Z("button", {
							class: "button button-danger",
							type: "button",
							disabled: s.value || j.value.includes(e.id),
							onClick: (t) => Be(e)
						}, z(D.value === e.id ? V.value.confirmRemove : V.value.remove), 9, hd)
					], 64))]))), 128))])
				]),
				Z("section", gd, [
					Z("h3", _d, z(V.value.resources), 1),
					Z("div", {
						class: "resource-views",
						role: "group",
						"aria-label": V.value.view
					}, [(Y(), X(J, null, q(o, (e) => Z("button", {
						key: e,
						class: "button button-quiet",
						type: "button",
						"aria-pressed": a.value === e,
						disabled: r.value || i.value || s.value,
						onClick: (t) => ke(e)
					}, z(V.value[e]), 9, yd)), 64))], 8, vd),
					a.value === "gallery" ? (Y(), X("p", bd, z(V.value.galleryHint), 1)) : Q("", !0),
					Z("div", xd, [
						Z("button", {
							class: "button button-quiet",
							type: "button",
							disabled: s.value || i.value || r.value,
							onClick: n[15] ||= (e) => {
								I.value = p.value.map((e) => e.id), le.value = !1;
							}
						}, z(V.value.selectLoaded), 9, Sd),
						Z("button", {
							class: "button button-quiet",
							type: "button",
							disabled: s.value,
							onClick: et
						}, z(V.value.clearSelection), 9, Cd),
						Z("span", wd, z(xe(V.value.selected, { count: I.value.length })), 1)
					]),
					I.value.length ? (Y(), X("form", {
						key: 1,
						class: "resource-batch",
						onSubmit: Na(nt, ["prevent"])
					}, [
						Z("label", null, [Z("span", null, z(V.value.batch), 1), K(Z("select", {
							"onUpdate:modelValue": n[16] ||= (e) => ae.value = e,
							disabled: s.value,
							onChange: n[17] ||= (e) => le.value = !1
						}, [(Y(), X(J, null, q([
							"move",
							"add_tags",
							"remove_tags",
							"recycle"
						], (e) => Z("option", {
							key: e,
							value: e
						}, z(V.value[e]), 9, Ed)), 64))], 40, Td), [[Ea, ae.value]])]),
						ae.value === "move" ? (Y(), X("label", Dd, [Z("span", null, z(V.value.destination), 1), K(Z("select", {
							"onUpdate:modelValue": n[18] ||= (e) => oe.value = e,
							disabled: s.value
						}, [n[27] ||= Z("option", { value: null }, "—", -1), (Y(!0), X(J, null, q(d.value, (e) => (Y(), X("option", {
							key: e.id,
							value: e.id
						}, z(e.name ?? V.value.root), 9, kd))), 128))], 8, Od), [[Ea, oe.value]])])) : Q("", !0),
						ae.value === "add_tags" || ae.value === "remove_tags" ? (Y(), X("fieldset", Ad, [Z("legend", null, z(V.value.selectedTags), 1), (Y(!0), X(J, null, q(f.value, (e) => (Y(), X("label", { key: e.id }, [K(Z("input", {
							"onUpdate:modelValue": n[19] ||= (e) => ce.value = e,
							type: "checkbox",
							value: e.id,
							disabled: s.value
						}, null, 8, jd), [[wa, ce.value]]), oi(" " + z(e.name), 1)]))), 128))])) : Q("", !0),
						le.value ? (Y(), X("div", Md, [Z("p", null, z(xe(V.value.batchConfirm, { count: ye.value.length })), 1), Z("ul", null, [(Y(!0), X(J, null, q(ye.value, (e) => (Y(), X("li", { key: e.id }, z(e.name) + " (#" + z(e.id) + ")", 1))), 128))])])) : Q("", !0),
						Z("button", {
							class: se(["button", ae.value === "recycle" ? "button-danger" : "button-secondary"]),
							type: "submit",
							disabled: s.value || r.value || i.value || !be.value
						}, z(le.value ? V.value.confirmRecycle : V.value.runBatch), 11, Nd),
						le.value ? (Y(), X("button", {
							key: 3,
							class: "button button-quiet",
							type: "button",
							onClick: n[20] ||= (e) => le.value = !1
						}, z(V.value.cancel), 1)) : Q("", !0)
					], 32)) : Q("", !0),
					ue.value.length ? (Y(), X("ul", Pd, [(Y(!0), X(J, null, q(ue.value, (e) => (Y(), X("li", {
						key: e.id,
						"data-state": e.state
					}, [oi(z(e.name) + " (#" + z(e.id) + "): " + z(e.state === "failed" ? V.value.failedItem : e.state === "uncertain" ? V.value.uncertainItem : V.value[e.state]) + " ", 1), e.code ? (Y(), X("code", Id, z(e.code), 1)) : Q("", !0)], 8, Fd))), 128))])) : Q("", !0),
					i.value ? (Y(), X("p", Ld, z(V.value.loading), 1)) : ve.value ? (Y(), X("p", Rd, z(V.value[ve.value]), 1)) : p.value.length ? Q("", !0) : (Y(), X("p", zd, z(V.value.emptyResources), 1)),
					p.value.length ? (Y(), X("ul", {
						key: 6,
						id: "resource-list",
						class: se(["library-list", `library-${a.value}`]),
						"aria-live": "polite"
					}, [(Y(!0), X(J, null, q(p.value, (e) => (Y(), X("li", { key: e.id }, [Z("label", Bd, [Z("input", {
						type: "checkbox",
						checked: I.value.includes(e.id),
						disabled: s.value || r.value || i.value,
						onChange: (t) => tt(e.id, t.target.checked)
					}, null, 40, Vd), oi(z(V.value.select) + " #" + z(e.id), 1)]), O.value === e.id && F.get(e.id) ? (Y(), X("form", {
						key: 0,
						class: "resource-editor",
						onSubmit: Na((t) => Qe(e), ["prevent"])
					}, [
						Z("label", null, [Z("span", null, z(V.value.name), 1), K(Z("input", {
							"onUpdate:modelValue": (t) => F.get(e.id).name = t,
							required: "",
							maxlength: "1024"
						}, null, 8, Ud), [[$, F.get(e.id).name]])]),
						Z("label", null, [Z("span", null, z(V.value.resourceTitle), 1), K(Z("input", {
							"onUpdate:modelValue": (t) => F.get(e.id).title = t,
							maxlength: "255"
						}, null, 8, Wd), [[$, F.get(e.id).title]])]),
						Z("label", Gd, [Z("span", null, z(V.value.resourceDescription), 1), K(Z("textarea", {
							"onUpdate:modelValue": (t) => F.get(e.id).description = t,
							maxlength: "4096",
							rows: "3"
						}, null, 8, Kd), [[$, F.get(e.id).description]])]),
						Z("label", null, [Z("span", null, z(V.value.destination), 1), K(Z("select", { "onUpdate:modelValue": (t) => F.get(e.id).folder_id = t }, [(Y(!0), X(J, null, q(d.value, (e) => (Y(), X("option", {
							key: e.id,
							value: e.id
						}, z(e.name ?? V.value.root), 9, Jd))), 128))], 8, qd), [[
							Ea,
							F.get(e.id).folder_id,
							void 0,
							{ number: !0 }
						]])]),
						Z("fieldset", Yd, [Z("legend", null, z(V.value.selectedTags), 1), (Y(!0), X(J, null, q(f.value, (t) => (Y(), X("label", { key: t.id }, [K(Z("input", {
							"onUpdate:modelValue": (t) => F.get(e.id).tag_ids = t,
							type: "checkbox",
							value: t.id
						}, null, 8, Xd), [[wa, F.get(e.id).tag_ids]]), oi(" " + z(t.name), 1)]))), 128))]),
						Z("div", Zd, [Z("button", {
							class: "button button-secondary",
							type: "submit",
							disabled: s.value
						}, z(V.value.save), 9, Qd), Z("button", {
							class: "button button-quiet",
							type: "button",
							onClick: (t) => {
								O.value = null, F.delete(e.id);
							}
						}, z(V.value.cancel), 9, $d)])
					], 40, Hd)) : (Y(), X(J, { key: 1 }, [
						a.value === "gallery" && _e.value ? (Y(), Zr(xo, {
							key: `${Rt(L)}-${e.id}`,
							src: `/api/v1/resources/${e.id}/preview`,
							name: e.name,
							unavailable: V.value.previewFailed
						}, null, 8, [
							"src",
							"name",
							"unavailable"
						])) : Q("", !0),
						Z("div", ef, [
							Z("strong", null, z(e.name), 1),
							e.title ? (Y(), X("span", tf, z(e.title), 1)) : Q("", !0),
							Z("code", null, z(xe(V.value.id, { id: e.id })), 1)
						]),
						Z("div", nf, [
							Z("span", null, z(Se(e.size_bytes)), 1),
							Z("span", null, z(new Date(e.updated_at).toLocaleString(t.value)), 1),
							Z("span", null, z(e.tag_ids.map((e) => f.value.find((t) => t.id === e)?.name).filter(Boolean).join(", ")), 1)
						]),
						Z("div", rf, [
							Z("a", {
								class: "button button-secondary",
								href: He(e.id),
								download: e.name
							}, z(V.value.download), 9, af),
							Z("button", {
								class: "button button-secondary",
								type: "button",
								onClick: (t) => Ue(e)
							}, z(V.value.shares), 9, of),
							Z("button", {
								class: "button button-quiet",
								type: "button",
								disabled: s.value || A.value.includes(e.id),
								onClick: (t) => Ve(e)
							}, z(V.value.edit), 9, sf),
							Z("button", {
								class: "button button-danger",
								type: "button",
								disabled: s.value || A.value.includes(e.id),
								onClick: (t) => $e(e)
							}, z(k.value === e.id ? V.value.confirmRecycle : V.value.recycle), 9, cf)
						])
					], 64))]))), 128))], 2)) : Q("", !0),
					h.value ? (Y(), X("button", {
						key: 7,
						id: "load-more-button",
						class: "button button-secondary library-more",
						type: "button",
						disabled: r.value || i.value || s.value,
						onClick: n[21] ||= (e) => Oe(!0)
					}, z(V.value.loadMore), 9, lf)) : Q("", !0)
				]),
				p.value.length ? (Y(), X("section", uf, [
					Z("h3", df, z(V.value.publicationTitle), 1),
					Z("div", ff, [(Y(!0), X(J, null, q(p.value, (e) => (Y(), X("button", {
						key: e.id,
						class: "button button-quiet",
						type: "button",
						"aria-pressed": N.value?.id === e.id,
						disabled: s.value,
						onClick: (t) => Ge(e)
					}, z(e.name), 9, pf))), 128))]),
					re.value ? (Y(), X("p", mf, z(V.value.publicationLoading), 1)) : N.value && P.value ? (Y(), X(J, { key: 1 }, [P.value.active_block ? (Y(), X("div", hf, [
						Z("strong", null, z(V.value.blocked), 1),
						Z("p", null, z(P.value.active_block.reason), 1),
						Z("time", { datetime: P.value.active_block.blocked_at }, z(new Date(P.value.active_block.blocked_at).toLocaleString(t.value)), 9, gf)
					])) : P.value.publication ? (Y(), X("div", _f, [
						Z("div", null, [Z("strong", null, z(qe(P.value.publication.state)), 1), Z("code", null, z(P.value.publication.public_id), 1)]),
						Z("dl", null, [
							Z("div", null, [Z("dt", null, z(V.value.publisher), 1), Z("dd", null, z(P.value.publication.publisher), 1)]),
							Z("div", null, [Z("dt", null, z(V.value.publishedAt), 1), Z("dd", null, z(new Date(P.value.publication.published_at).toLocaleString(t.value)), 1)]),
							Z("div", null, [Z("dt", null, z(V.value.views), 1), Z("dd", null, z(P.value.publication.view_count), 1)]),
							Z("div", null, [Z("dt", null, z(V.value.downloads), 1), Z("dd", null, z(P.value.publication.download_count), 1)])
						]),
						P.value.publication.state === "active" ? (Y(), X("div", vf, [Z("a", {
							class: "button button-secondary",
							href: `/r/${P.value.publication.public_id}`
						}, z(V.value.detailLink), 9, yf), Z("a", {
							class: "button button-secondary",
							href: Je()
						}, z(V.value.rawLink), 9, bf)])) : Q("", !0),
						Z("div", xf, [
							P.value.publication.state === "active" ? (Y(), X("button", {
								key: 0,
								class: "button button-quiet",
								type: "button",
								disabled: s.value || ie.value.includes(N.value.id),
								onClick: n[22] ||= (e) => Ze("unpublish")
							}, z(V.value.unpublish), 9, Sf)) : Q("", !0),
							P.value.publication.state === "unpublished" ? (Y(), X("button", {
								key: 1,
								class: "button button-primary",
								type: "button",
								disabled: s.value || ie.value.includes(N.value.id),
								onClick: n[23] ||= (e) => Ze("republish")
							}, z(V.value.republish), 9, Cf)) : Q("", !0),
							P.value.publication.state === "hidden" ? Q("", !0) : (Y(), X("button", {
								key: 2,
								class: "button button-quiet",
								type: "button",
								disabled: s.value || ie.value.includes(N.value.id),
								onClick: n[24] ||= (e) => Ze("rotate")
							}, z(V.value.rotate), 9, wf))
						])
					])) : (Y(), X("div", Tf, [Z("p", null, z(V.value.publicationNone), 1), Z("button", {
						class: "button button-primary",
						type: "button",
						disabled: s.value || ie.value.includes(N.value.id),
						onClick: n[25] ||= (e) => Ze("publish")
					}, z(V.value.publish), 9, Ef)]))], 64)) : Q("", !0)
				])) : Q("", !0)
			], 64)) : Q("", !0)
		]));
	}
}), Of = {
	class: "recycle-panel",
	"aria-labelledby": "recycle-title"
}, kf = { class: "recycle-heading" }, Af = { class: "sequence" }, jf = { id: "recycle-title" }, Mf = ["disabled"], Nf = ["role"], Pf = {
	key: 1,
	class: "status-line",
	role: "status"
}, Ff = {
	key: 2,
	class: "recycle-empty"
}, If = {
	key: 3,
	class: "recycle-list",
	"aria-live": "polite"
}, Lf = { class: "recycle-name" }, Rf = { class: "recycle-actions" }, zf = [
	"aria-label",
	"disabled",
	"onClick"
], Bf = [
	"aria-label",
	"disabled",
	"onClick"
], Vf = ["disabled"], Hf = /* @__PURE__ */ Pn({
	__name: "RecyclePanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G([]), o = /* @__PURE__ */ G(!1), s = /* @__PURE__ */ G(null), c = /* @__PURE__ */ G(null), l = /* @__PURE__ */ G([]), u = /* @__PURE__ */ G(null), d = /* @__PURE__ */ G(null), f = /* @__PURE__ */ G(""), p = 0, m = !1, h = ji(() => t.value === "en" ? {
			sequence: "03 / Recycle bin",
			title: "Recoverable files",
			description: "Restore resources or request permanent deletion before background cleanup claims them.",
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
			description: "在后台清理任务领取前恢复资源，或请求永久删除。",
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
		function g(e, t) {
			let n = e;
			for (let [e, r] of Object.entries(t)) n = n.replaceAll(`{${e}}`, String(r));
			return n;
		}
		function _(e) {
			return e < 1024 ? `${e} B` : e < 1048576 ? `${(e / 1024).toFixed(1)} KiB` : e < 1073741824 ? `${(e / 1048576).toFixed(1)} MiB` : `${(e / 1073741824).toFixed(1)} GiB`;
		}
		function v(e) {
			return new Date(e).toLocaleString(t.value);
		}
		function y(e) {
			return typeof e == "object" && e && "code" in e && typeof e.code == "string" ? e.code : "";
		}
		function b(e) {
			i.value = e, window.dispatchEvent(new CustomEvent("gfs:recycle-busy", { detail: { busy: e } }));
		}
		function x(e) {
			return typeof e == "object" && e && "status" in e && Number.isInteger(e.status) ? Number(e.status) : 0;
		}
		async function S(e = !1) {
			if (!n.value || i.value) return !1;
			if (r.value) return e || (m = !0), !1;
			let t = p, u = e ? s.value : null;
			c.value = null, r.value = !0, f.value = "";
			try {
				let r = sc(await window.gfsRecycleAPI.list(u), "recycled");
				if (!n.value || t !== p) return !1;
				if (e) {
					let e = new Set(a.value.map((e) => e.id));
					if (r.resources.some((t) => e.has(t.id))) throw Error("duplicate recycled resource");
					a.value = [...a.value, ...r.resources];
				} else a.value = r.resources;
				return o.value = r.has_more, s.value = r.next_cursor, e || (l.value = []), !0;
			} catch {
				return n.value && t === p && (f.value = "error"), !1;
			} finally {
				t === p && (r.value = !1, m && n.value && !i.value && (m = !1, S(!1)));
			}
		}
		async function C(e, t, r) {
			l.value = [.../* @__PURE__ */ new Set([...l.value, e.id])], c.value = null;
			try {
				let i = oc(await window.gfsRecycleAPI.get(e.id), e.id);
				if (!n.value || r !== p) return;
				i.state === "active" ? (a.value = a.value.filter((t) => t.id !== e.id), window.gfsRecycleAPI.refreshActive(i)) : a.value = a.value.map((e) => e.id === i.id ? i : e), f.value = t;
			} catch (i) {
				if (!n.value || r !== p) return;
				if (y(i) === "not_found" || x(i) === 404) {
					a.value = a.value.filter((t) => t.id !== e.id), f.value = t;
					return;
				}
				f.value = "error";
			}
		}
		async function w(e, t) {
			if (i.value || r.value || l.value.includes(e.id)) return;
			if (t === "restore" && (c.value = null), t === "purge" && c.value !== e.id) {
				c.value = e.id;
				return;
			}
			let o = p;
			c.value = null, u.value = e.id, d.value = t, b(!0), f.value = "";
			try {
				if (t === "restore" ? await window.gfsRecycleAPI.restore(e.id) : await window.gfsRecycleAPI.purge(e.id), !n.value || o !== p) return;
				if (a.value = a.value.filter((t) => t.id !== e.id), f.value = t === "restore" ? "restored" : "purged", t === "restore") try {
					let t = oc(await window.gfsRecycleAPI.get(e.id), e.id, "active");
					if (!n.value || o !== p) return;
					window.gfsRecycleAPI.refreshActive(t);
				} catch {}
			} catch (t) {
				if (!n.value || o !== p) return;
				let r = y(t);
				if (r === "resource_mutation_busy") {
					f.value = "error";
					return;
				}
				if (r === "service_unavailable" || r === "conflict" || r === "response_contract_mismatch" || [
					0,
					409,
					502,
					503,
					504
				].includes(x(t))) {
					await C(e, r === "conflict" || x(t) === 409 ? "conflict" : "uncertain", o);
					return;
				}
				f.value = "error";
			} finally {
				o === p && (u.value = null, d.value = null, b(!1), m && n.value && (m = !1, S(!1)));
			}
		}
		function ee() {
			p++, r.value = !1, b(!1), a.value = [], o.value = !1, s.value = null, c.value = null, l.value = [], u.value = null, d.value = null, f.value = "", m = !1;
		}
		function T(e) {
			n.value = !!e.detail?.authenticated, ee(), n.value && S();
		}
		function te(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function E() {
			n.value && (r.value || i.value ? m = !0 : S(!1));
		}
		return Wn(() => {
			window.addEventListener("gfs:session", T), window.addEventListener("gfs:locale", te), window.addEventListener("gfs:recycle-changed", E), document.getElementById("app-view")?.hidden === !1 && (n.value = !0, S());
		}), Gn(() => {
			ee(), window.removeEventListener("gfs:session", T), window.removeEventListener("gfs:locale", te), window.removeEventListener("gfs:recycle-changed", E);
		}), (e, t) => (Y(), X("section", Of, [
			Z("header", kf, [Z("div", null, [
				Z("p", Af, z(h.value.sequence), 1),
				Z("h2", jf, z(h.value.title), 1),
				Z("p", null, z(h.value.description), 1)
			]), Z("button", {
				class: "button button-quiet",
				type: "button",
				disabled: r.value || i.value,
				onClick: t[0] ||= (e) => S(!1)
			}, z(h.value.refresh), 9, Mf)]),
			f.value ? (Y(), X("p", {
				key: 0,
				class: se(["status-line", { error: f.value === "error" || f.value === "uncertain" || f.value === "conflict" }]),
				role: f.value === "error" ? "alert" : "status"
			}, z(h.value[f.value]), 11, Nf)) : Q("", !0),
			r.value && a.value.length === 0 ? (Y(), X("p", Pf, z(h.value.loading), 1)) : !r.value && a.value.length === 0 ? (Y(), X("p", Ff, z(h.value.empty), 1)) : (Y(), X("ul", If, [(Y(!0), X(J, null, q(a.value, (e) => (Y(), X("li", { key: e.id }, [
				Z("div", Lf, [Z("strong", null, z(e.name), 1), Z("code", null, z(g(h.value.id, { id: e.id })), 1)]),
				Z("dl", null, [Z("div", null, [Z("dt", null, z(h.value.size), 1), Z("dd", null, z(_(e.size_bytes)), 1)]), Z("div", null, [Z("dt", null, z(h.value.updated), 1), Z("dd", null, z(v(e.updated_at)), 1)])]),
				Z("div", Rf, [Z("button", {
					class: "button button-secondary",
					type: "button",
					"aria-label": `${h.value.restore}: ${e.name}`,
					disabled: i.value || r.value || l.value.includes(e.id),
					onClick: (t) => w(e, "restore")
				}, z(u.value === e.id && d.value === "restore" ? h.value.restoring : h.value.restore), 9, zf), Z("button", {
					class: "button button-danger",
					type: "button",
					"aria-label": `${c.value === e.id ? h.value.confirmPurge : h.value.purge}: ${e.name}`,
					disabled: i.value || r.value || l.value.includes(e.id),
					onClick: (t) => w(e, "purge")
				}, z(u.value === e.id && d.value === "purge" ? h.value.purging : c.value === e.id ? h.value.confirmPurge : h.value.purge), 9, Bf)])
			]))), 128))])),
			o.value ? (Y(), X("button", {
				key: 4,
				class: "button button-secondary recycle-more",
				type: "button",
				disabled: r.value || i.value,
				onClick: t[1] ||= (e) => S(!0)
			}, z(h.value.loadMore), 9, Vf)) : Q("", !0)
		]));
	}
}), Uf = /^gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/;
function Wf(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function Gf(e, t) {
	let n = Object.keys(e).sort();
	return n.length === t.length && n.every((e, n) => e === [...t].sort()[n]);
}
function Kf(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function qf(e) {
	return Number.isSafeInteger(e) && Number(e) >= 0;
}
function Jf(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function Yf(e, t = !1) {
	return t && e === null || typeof e == "string" && e.length > 0;
}
function Xf(e, t, n, r) {
	return typeof e == "string" && e === `${r}/s/${t}${n}`;
}
function Zf(e) {
	return /^\/s\/(gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048])$/.exec(e)?.[1] ?? null;
}
function Qf(e, t, n = location.origin) {
	if (!Uf.test(t)) throw Error("invalid share metadata response");
	let r = Wf(e), i = Wf(r?.share);
	if (!r || !Gf(r, ["share"]) || !i || !Gf(i, [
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
	]) || i.target_type !== "resource" && i.target_type !== "folder" || !Kf(i.target_id) || !Yf(i.name, i.target_type === "folder") || typeof i.sharer_display_name != "string" || i.sharer_display_name.length === 0 || !Jf(i.created_at) || !Jf(i.expires_at) || !qf(i.page_views) || !qf(i.consumed_downloads) || !(i.max_downloads === null || Kf(i.max_downloads)) || !(i.remaining_downloads === null || qf(i.remaining_downloads)) || i.max_downloads === null != (i.remaining_downloads === null)) throw Error("invalid share metadata response");
	if (i.target_type === "resource") {
		if (!qf(i.size_bytes) || i.type !== "file" && i.type !== "text" || !(i.thumbnail_url === null || Xf(i.thumbnail_url, t, "/thumbnail", n)) || !Xf(i.download_url, t, "/download", n)) throw Error("invalid share metadata response");
	} else if (i.size_bytes !== null || i.type !== null || i.thumbnail_url !== null || i.download_url !== null) throw Error("invalid share metadata response");
	return i;
}
function $f(e, t) {
	let n = Wf(e);
	return n && Gf(n, ["folder_id", "name"]) && Kf(n.folder_id) && Yf(n.name, t) ? n : null;
}
function ep(e, t, n = location.origin) {
	if (!Uf.test(t)) throw Error("invalid share entries response");
	let r = Wf(e), i = $f(r?.current_folder, !0), a = r?.parent_folder === null ? null : $f(r?.parent_folder, !0);
	if (!r || !Gf(r, [
		"current_folder",
		"parent_folder",
		"folders",
		"files",
		"has_more",
		"next_cursor"
	]) || !i || r.parent_folder !== null && !a || !Array.isArray(r.folders) || !Array.isArray(r.files) || typeof r.has_more != "boolean" || !(r.next_cursor === null || typeof r.next_cursor == "string" && r.next_cursor.length > 0 && r.next_cursor.length <= 4096) || r.has_more !== (typeof r.next_cursor == "string")) throw Error("invalid share entries response");
	let o = r.folders.map((e) => $f(e, !1));
	if (o.some((e) => e === null)) throw Error("invalid share entries response");
	for (let e of r.files) {
		let r = Wf(e);
		if (!r || !Gf(r, [
			"resource_id",
			"name",
			"size_bytes",
			"type",
			"thumbnail_url",
			"download_url"
		]) || !Kf(r.resource_id) || !Yf(r.name) || !qf(r.size_bytes) || r.type !== "file" && r.type !== "text" || !(r.thumbnail_url === null || Xf(r.thumbnail_url, t, `/files/${r.resource_id}/thumbnail`, n)) || !Xf(r.download_url, t, `/files/${r.resource_id}/download`, n)) throw Error("invalid share entries response");
	}
	return {
		...r,
		current_folder: i,
		parent_folder: a,
		folders: o,
		files: r.files
	};
}
function tp(e, t) {
	let n = new URLSearchParams({ limit: "50" });
	return e !== null && n.set("folder_id", String(e)), t && n.set("cursor", t), n.toString().replaceAll("+", "%20");
}
function np(e, t) {
	return typeof e == "string" && e.length > 0 && [...e].length <= t && e.trim() === e && !/\p{Cc}/u.test(e);
}
function rp(e) {
	let t = Wf(e);
	if (!t || !Gf(t, [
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
	]) || !Kf(t.id) || t.target_type !== "resource" && t.target_type !== "folder" || !Kf(t.target_id) || !np(t.sharer_display_name, 191) || t.status !== "active" && t.status !== "expired" && t.status !== "revoked" || !Jf(t.expires_at) || !Jf(t.created_at) || Date.parse(t.created_at) >= Date.parse(t.expires_at) || !(t.revoked_at === null || Jf(t.revoked_at)) || t.status === "revoked" != (t.revoked_at !== null) || !(t.max_downloads === null || Kf(t.max_downloads)) || !qf(t.consumed_downloads) || !(t.remaining_downloads === null || qf(t.remaining_downloads)) || t.max_downloads === null != (t.remaining_downloads === null) || !qf(t.page_views)) return null;
	let n = Date.parse(t.expires_at) <= Date.now();
	return t.status === "active" && n || t.status === "expired" && !n || t.max_downloads !== null && (Number(t.consumed_downloads) > Number(t.max_downloads) || Number(t.remaining_downloads) > Number(t.max_downloads) - Number(t.consumed_downloads) || (t.status === "expired" || t.status === "revoked") && t.remaining_downloads !== 0) ? null : t;
}
function ip(e, t = null) {
	let n = Wf(e);
	if (t !== null && !Kf(t) || !n || !Gf(n, [
		"shares",
		"has_more",
		"next_before_id"
	]) || !Array.isArray(n.shares) || typeof n.has_more != "boolean" || !(n.next_before_id === null || Kf(n.next_before_id)) || n.has_more !== (n.next_before_id !== null)) throw Error("invalid share management response");
	let r = n.shares.map(rp);
	if (r.some((e) => e === null) || r.some((e, n) => t !== null && Number(e?.id) >= t || n > 0 && Number(r[n - 1]?.id) <= Number(e?.id)) || n.has_more && (r.length === 0 || n.next_before_id !== r.at(-1)?.id)) throw Error("invalid share management response");
	return {
		shares: r,
		has_more: n.has_more,
		next_before_id: n.next_before_id
	};
}
function ap(e, t, n = location.origin) {
	let r = Wf(e), i = rp(r?.share);
	if (!Kf(t.target_id) || t.target_type !== "resource" && t.target_type !== "folder" || !r || !Gf(r, [
		"share",
		"detail_url",
		"download_url"
	]) || !i || i.target_type !== t.target_type || i.target_id !== t.target_id || i.status !== "active" || i.created_at >= i.expires_at || Date.parse(i.expires_at) !== Date.parse(t.expires_at) || i.max_downloads !== t.max_downloads || i.consumed_downloads !== 0 || i.page_views !== 0 || i.remaining_downloads !== t.max_downloads || typeof r.detail_url != "string") throw Error("invalid share creation response");
	let a = RegExp(`^${n.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}/s/(gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048])$`).exec(r.detail_url)?.[1];
	if (!a || t.target_type === "resource" && !Xf(r.download_url, a, "/download", n) || t.target_type === "folder" && r.download_url !== null) throw Error("invalid share creation response");
	return r;
}
function op(e, t) {
	let n = Wf(e);
	if (!Kf(t) || !n || !Gf(n, ["revoked_share_id"]) || n.revoked_share_id !== t) throw Error("invalid share revocation response");
	return t;
}
function sp(e) {
	let t = Wf(e), n = [
		"can_login",
		"can_upload_web",
		"can_upload_api",
		"can_publish_public",
		"can_create_private_share",
		"can_share_folder",
		"can_create_api_token"
	];
	return t && Gf(t, n) && n.every((e) => typeof t[e] == "boolean") ? t : null;
}
function cp(e) {
	let t = Wf(e), n = [
		"storage_quota_bytes",
		"max_file_size_bytes",
		"max_file_count",
		"monthly_egress_bytes",
		"download_bandwidth_bps",
		"max_share_lifetime_seconds",
		"max_share_downloads"
	];
	return t && Gf(t, n) && n.every((e) => qf(t[e])) ? t : null;
}
function lp(e) {
	let t = Wf(e), n = Wf(t?.policy), r = Wf(n?.group), i = sp(n?.capabilities), a = cp(n?.numeric_limits), o = cp(n?.system_hard_limits);
	if (!t || !Gf(t, ["policy"]) || !n || !Gf(n, [
		"user_id",
		"group",
		"override_policy_version",
		"capabilities",
		"numeric_limits",
		"system_hard_limits"
	]) || !Kf(n.user_id) || !Kf(n.override_policy_version) || !r || !Gf(r, [
		"id",
		"name",
		"system_key",
		"status",
		"policy_version"
	]) || !Kf(r.id) || typeof r.name != "string" || r.system_key !== null && r.system_key !== "default_admin" && r.system_key !== "default_user" || r.status !== "active" && r.status !== "disabled" || !Kf(r.policy_version) || !i || !a || !o || !Kf(a.max_share_lifetime_seconds) || o.max_share_lifetime_seconds !== 31536e3 || o.max_share_downloads !== 0 || a.max_share_lifetime_seconds > o.max_share_lifetime_seconds) throw Error("invalid Share policy response");
	return {
		can_create_private_share: i.can_create_private_share,
		can_share_folder: i.can_share_folder,
		max_share_lifetime_seconds: a.max_share_lifetime_seconds,
		max_share_downloads: a.max_share_downloads
	};
}
// src/ShareDetail.vue?vue&type=script&setup=true&lang.ts
var up = { class: "share-page" }, dp = { class: "share-header" }, fp = {
	class: "share-content",
	"aria-labelledby": "share-title"
}, pp = { class: "sequence" }, mp = {
	key: 0,
	id: "share-title",
	role: "status"
}, hp = {
	id: "share-title",
	role: "alert"
}, gp = { class: "share-intro" }, _p = { id: "share-title" }, vp = ["src"], yp = { class: "share-facts" }, bp = { key: 0 }, xp = {
	key: 0,
	role: "alert"
}, Sp = {
	key: 1,
	class: "share-actions"
}, Cp = ["href", "aria-label"], wp = ["aria-label"], Tp = ["aria-label"], Ep = ["disabled"], Dp = {
	key: 1,
	class: "status-line",
	role: "status"
}, Op = {
	key: 2,
	class: "share-empty"
}, kp = {
	key: 3,
	class: "share-entries"
}, Ap = ["disabled", "onClick"], jp = ["src"], Mp = { class: "share-file-actions" }, Np = ["href", "aria-label"], Pp = ["aria-label", "onClick"], Fp = {
	class: "status-line error",
	role: "alert"
}, Ip = ["disabled"], Lp = /* @__PURE__ */ Pn({
	__name: "ShareDetail",
	setup(e) {
		let t = Zf(location.pathname) ?? "", n = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), r = /* @__PURE__ */ G(null), i = /* @__PURE__ */ G(null), a = /* @__PURE__ */ G(!1), o = /* @__PURE__ */ G(!1), s = /* @__PURE__ */ G(!1), c = /* @__PURE__ */ G(null), l = /* @__PURE__ */ G(""), u = null, d = ji(() => n.value === "en" ? {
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
		}), f = ji(() => (i.value?.folders.length ?? 0) + (i.value?.files.length ?? 0));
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
					let a = n ? i.value?.next_cursor ?? null : null, o = await fetch(`/s/${t}/entries?${tp(e, a)}`, {
						credentials: "omit",
						headers: { Accept: "application/json" }
					});
					if (o.status === 404 || o.status === 410) {
						i.value = null, r.value = null, s.value = !0;
						return;
					}
					if (!o.ok) throw Error("entries request failed");
					let c = ep(await o.json(), t);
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
			l.value = await Ko(e) ? e : "failed", window.setTimeout(() => {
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
					r.value = Qf(await e.json(), t), r.value.target_type === "folder" && await h(null);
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
		return Wn(() => {
			window.addEventListener("gfs:locale", p), _();
		}), Gn(() => window.removeEventListener("gfs:locale", p)), (e, t) => (Y(), X("main", up, [Z("header", dp, [t[4] ||= Z("a", {
			class: "share-wordmark",
			href: "/",
			"aria-label": "GFS"
		}, "GFS", -1), Z("span", null, z(d.value.private), 1)]), Z("section", fp, [Z("p", pp, z(d.value.eyebrow), 1), a.value ? (Y(), X("h1", mp, z(d.value.loading), 1)) : r.value ? (Y(), X(J, { key: 2 }, [
			Z("div", gp, [Z("div", null, [Z("h1", _p, z(r.value.name || d.value.browse), 1), Z("p", null, [oi(z(d.value.sharedBy) + " ", 1), Z("strong", null, z(r.value.sharer_display_name), 1)])]), r.value.thumbnail_url ? (Y(), X("img", {
				key: 0,
				class: "share-preview",
				src: r.value.thumbnail_url,
				alt: ""
			}, null, 8, vp)) : Q("", !0)]),
			Z("dl", yp, [
				Z("div", null, [Z("dt", null, z(d.value.created), 1), Z("dd", null, z(m(r.value.created_at)), 1)]),
				Z("div", null, [Z("dt", null, z(d.value.expires), 1), Z("dd", null, z(m(r.value.expires_at)), 1)]),
				Z("div", null, [Z("dt", null, z(d.value.type), 1), Z("dd", null, z(v(r.value)), 1)]),
				r.value.size_bytes === null ? Q("", !0) : (Y(), X("div", bp, [Z("dt", null, z(d.value.size), 1), Z("dd", null, z(Rt(_o)(r.value.size_bytes, n.value)), 1)])),
				Z("div", null, [Z("dt", null, z(d.value.views), 1), Z("dd", null, z(r.value.page_views), 1)]),
				Z("div", null, [Z("dt", null, z(d.value.downloads), 1), Z("dd", null, z(r.value.consumed_downloads), 1)]),
				Z("div", null, [Z("dt", null, z(d.value.maximum), 1), Z("dd", null, z(r.value.max_downloads ?? d.value.unlimited), 1)]),
				Z("div", null, [Z("dt", null, z(d.value.remaining), 1), Z("dd", null, z(r.value.remaining_downloads === null ? d.value.unlimited : r.value.remaining_downloads), 1)])
			]),
			l.value === "failed" ? (Y(), X("p", xp, z(n.value === "en" ? "Copy failed. Copy the download link manually." : "复制失败，请手动复制下载链接。"), 1)) : Q("", !0),
			r.value.download_url ? (Y(), X("div", Sp, [Z("a", {
				class: "button button-primary",
				href: r.value.download_url,
				"aria-label": `${d.value.download}: ${r.value.name}`
			}, z(d.value.download), 9, Cp), Z("button", {
				class: "button button-secondary",
				type: "button",
				"aria-label": `${d.value.copy}: ${r.value.name}`,
				onClick: t[0] ||= (e) => g(r.value.download_url)
			}, z(l.value === r.value.download_url ? d.value.copied : d.value.copy), 9, wp)])) : Q("", !0),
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
				}, z(d.value.parent), 9, Ep)) : Q("", !0),
				o.value && !i.value ? (Y(), X("p", Dp, z(d.value.loading), 1)) : i.value && f.value === 0 ? (Y(), X("p", Op, z(d.value.empty), 1)) : i.value ? (Y(), X("ul", kp, [(Y(!0), X(J, null, q(i.value.folders, (e) => (Y(), X("li", { key: `folder-${e.folder_id}` }, [Z("button", {
					class: "share-folder",
					type: "button",
					disabled: o.value,
					onClick: (t) => h(e.folder_id)
				}, [
					Z("span", null, z(d.value.folder), 1),
					Z("strong", null, z(e.name), 1),
					t[5] ||= Z("span", { "aria-hidden": "true" }, "→", -1)
				], 8, Ap)]))), 128)), (Y(!0), X(J, null, q(i.value.files, (e) => (Y(), X("li", {
					key: `file-${e.resource_id}`,
					class: se(["share-file", { "without-thumbnail": !e.thumbnail_url }])
				}, [
					e.thumbnail_url ? (Y(), X("img", {
						key: 0,
						src: e.thumbnail_url,
						alt: ""
					}, null, 8, jp)) : Q("", !0),
					Z("div", null, [
						Z("span", null, z(v(e)), 1),
						Z("strong", null, z(e.name), 1),
						Z("small", null, z(Rt(_o)(e.size_bytes, n.value)), 1)
					]),
					Z("div", Mp, [Z("a", {
						class: "button button-primary",
						href: e.download_url,
						"aria-label": `${d.value.download}: ${e.name}`
					}, z(d.value.download), 9, Np), Z("button", {
						class: "button button-secondary",
						type: "button",
						"aria-label": `${d.value.copy}: ${e.name}`,
						onClick: (t) => g(e.download_url)
					}, z(l.value === e.download_url ? d.value.copied : d.value.copy), 9, Pp)])
				], 2))), 128))])) : Q("", !0),
				c.value ? (Y(), X(J, { key: 4 }, [Z("p", Fp, z(d.value.folderFailed), 1), Z("button", {
					type: "button",
					class: "button button-secondary share-retry",
					onClick: t[2] ||= (e) => c.value && h(c.value.id, c.value.append)
				}, z(d.value.retry), 1)], 64)) : Q("", !0),
				i.value?.next_cursor && !c.value?.append ? (Y(), X("button", {
					key: 5,
					class: "button button-secondary share-more",
					type: "button",
					disabled: o.value,
					onClick: t[3] ||= (e) => h(Rt(u), !0)
				}, z(d.value.more), 9, Ip)) : Q("", !0)
			], 8, Tp)) : Q("", !0)
		], 64)) : (Y(), X(J, { key: 1 }, [Z("h1", hp, z(s.value ? d.value.unavailable : d.value.readFailed), 1), Z("button", {
			type: "button",
			class: "button button-secondary share-retry",
			onClick: _
		}, z(d.value.retry), 1)], 64))])]));
	}
}), Rp = { class: "share-manager-header" }, zp = { class: "sequence" }, Bp = { id: "share-manager-title" }, Vp = {
	key: 0,
	class: "share-manager-target"
}, Hp = { class: "share-manager-header-actions" }, Up = ["aria-label"], Wp = ["aria-pressed"], Gp = ["aria-pressed"], Kp = ["aria-label", "disabled"], qp = {
	class: "share-manager-create",
	"aria-labelledby": "share-create-title"
}, Jp = { id: "share-create-title" }, Yp = {
	key: 0,
	class: "status-line error",
	role: "status"
}, Xp = {
	key: 1,
	class: "status-line error",
	role: "status"
}, Zp = ["max"], Qp = ["disabled"], $p = ["role"], em = { class: "one-time-label" }, tm = {
	key: 0,
	role: "alert"
}, nm = { key: 1 }, rm = {
	class: "share-manager-index",
	"aria-labelledby": "share-index-title"
}, im = { class: "share-manager-index-heading" }, am = { id: "share-index-title" }, om = ["disabled"], sm = {
	key: 0,
	class: "status-line",
	role: "status"
}, cm = {
	key: 1,
	class: "share-manager-empty"
}, lm = {
	key: 2,
	class: "share-manager-list",
	"aria-live": "polite"
}, um = { class: "share-manager-identity" }, dm = ["data-state"], fm = ["disabled", "onClick"], pm = ["disabled"], mm = /* @__PURE__ */ Pn({
	__name: "SharePanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(null), i = /* @__PURE__ */ G(null), a = /* @__PURE__ */ G(null), o = /* @__PURE__ */ G([]), s = /* @__PURE__ */ G(!1), c = /* @__PURE__ */ G(!1), l = /* @__PURE__ */ G(!1), u = /* @__PURE__ */ G(!1), d = /* @__PURE__ */ G(null), f = /* @__PURE__ */ G(""), p = /* @__PURE__ */ G(""), m = /* @__PURE__ */ G(null), h = /* @__PURE__ */ G(""), g = /* @__PURE__ */ G(null), _ = /* @__PURE__ */ G([]), v = /* @__PURE__ */ G(!1), y = /* @__PURE__ */ G(""), b = /* @__PURE__ */ G(""), x = /* @__PURE__ */ G(null), S = 0, C = ji(() => t.value === "en" ? {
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
		function w(e, t) {
			let n = e;
			for (let [e, r] of Object.entries(t)) n = n.replaceAll(`{${e}}`, String(r));
			return n;
		}
		function ee(e) {
			return (/* @__PURE__ */ new Date(e.getTime() - e.getTimezoneOffset() * 6e4)).toISOString().slice(0, 19);
		}
		function T() {
			let e = a.value?.max_share_lifetime_seconds ?? 604800, t = Math.min(604800, Math.max(1, e - Math.min(5, Math.floor(e / 2))));
			f.value = ee(new Date(Date.now() + t * 1e3)), p.value = a.value?.max_share_downloads ? String(a.value.max_share_downloads) : "";
		}
		function te() {
			m.value = null, h.value = "";
		}
		function E(e, t = "") {
			y.value = e, b.value = t;
		}
		function ne(e) {
			return typeof e == "object" && e && "status" in e && Number.isInteger(e.status) ? Number(e.status) : 0;
		}
		function D(e) {
			return typeof e == "object" && e && "code" in e && typeof e.code == "string" ? e.code : "";
		}
		function O(e) {
			return D(e) !== "resource_mutation_busy" && ([
				0,
				500,
				502,
				503,
				504
			].includes(ne(e)) || D(e) === "response_contract_mismatch");
		}
		async function k(e) {
			c.value = !0;
			try {
				let t = lp(await window.gfsShareAPI.policy());
				if (!n.value || e !== S || !i.value) return;
				a.value = t, T();
			} catch {
				n.value && e === S && E("error", C.value.failed);
			} finally {
				e === S && (c.value = !1);
			}
		}
		async function A(e = !1) {
			if (!n.value || s.value) return !1;
			let t = S, r = e ? d.value : null;
			s.value = !0, e || E("", "");
			try {
				let a = ip(await window.gfsShareAPI.list(r), r);
				if (!n.value || t !== S || !i.value) return !1;
				if (e) {
					let e = new Set(o.value.map((e) => e.id));
					if (a.shares.some((t) => e.has(t.id))) throw Error("duplicate Share page");
					o.value = [...o.value, ...a.shares];
				} else o.value = a.shares;
				return u.value = a.has_more, d.value = a.next_before_id, !0;
			} catch {
				return n.value && t === S && E("error", C.value.unavailable), !1;
			} finally {
				t === S && (s.value = !1);
			}
		}
		function j() {
			if (!i.value || !a.value) return null;
			let e = new Date(f.value), t = Date.now();
			if (!f.value || Number.isNaN(e.getTime()) || e.getTime() <= t || e.getTime() > t + a.value.max_share_lifetime_seconds * 1e3) return E("error", C.value.expiryInvalid), null;
			let n = a.value.max_share_downloads, r = p.value === "" ? null : Number(p.value);
			return r === null && n === 0 || Number.isSafeInteger(r) && Number(r) > 0 && (n === 0 || Number(r) <= n) ? {
				target_type: i.value.targetType,
				target_id: i.value.targetID,
				expires_at: e.toISOString(),
				max_downloads: r
			} : (E("error", C.value.downloadsInvalid), null);
		}
		async function M() {
			if (l.value || s.value || c.value || v.value || !a.value?.can_create_private_share || i.value?.targetType === "folder" && !a.value.can_share_folder) return;
			let e = j();
			if (!e) return;
			let t = S;
			l.value = !0, te(), E("", "");
			try {
				let r = ap(await window.gfsShareAPI.create(e), e);
				if (!n.value || t !== S || i.value?.targetID !== e.target_id || i.value.targetType !== e.target_type) return;
				m.value = r, o.value = [r.share, ...o.value.filter((e) => e.id !== r.share.id)], T(), E("success", C.value.createdOK), await tn(), x.value?.focus();
			} catch (e) {
				if (!n.value || t !== S) return;
				O(e) ? (v.value = !0, E("uncertain", C.value.uncertainCreate)) : E("error", C.value.failed);
			} finally {
				t === S && (l.value = !1);
			}
		}
		async function N(e, t) {
			let r = null;
			for (; n.value && t === S;) {
				let t = ip(await window.gfsShareAPI.list(r), r), n = t.shares.find((t) => t.id === e);
				if (n) return n;
				if (!t.has_more || t.shares.at(-1).id < e) return null;
				r = t.next_before_id;
			}
			return null;
		}
		async function P(e, t) {
			if (!n.value || t !== S) return;
			g.value = null, m.value?.share.id === e && te();
			let r = await A(!1);
			n.value && t === S && (r ? E("success", C.value.revokedOK) : (o.value = o.value.filter((t) => t.id !== e), E("error", `${C.value.revokedOK} ${C.value.unavailable}`)));
		}
		async function re(e) {
			if (e.status === "revoked" || l.value || s.value || _.value.includes(e.id)) return;
			if (g.value !== e.id) {
				g.value = e.id;
				return;
			}
			let t = S;
			l.value = !0, E("", "");
			try {
				op(await window.gfsShareAPI.revoke(e.id), e.id), await P(e.id, t);
			} catch (r) {
				if (!n.value || t !== S) return;
				if (O(r)) {
					try {
						if ((await N(e.id, t))?.status === "revoked") {
							await P(e.id, t);
							return;
						}
					} catch {}
					if (!n.value || t !== S) return;
					_.value = [.../* @__PURE__ */ new Set([..._.value, e.id])], E("uncertain", C.value.uncertainRevoke);
				} else E("error", C.value.failed);
			} finally {
				t === S && (l.value = !1);
			}
		}
		async function ie(e, t) {
			let n = m.value;
			if (!n || !r.value?.open) return;
			let i = await Ko(e, r.value);
			m.value === n && (h.value = i ? t : "failed");
		}
		function F(e) {
			return e === "active" ? C.value.active : e === "expired" ? C.value.expired : C.value.revoked;
		}
		function I(e) {
			return new Date(e).toLocaleString(t.value);
		}
		function ae(e) {
			return `${e.target_type === "resource" ? C.value.resource : C.value.folder} #${e.target_id}`;
		}
		function oe(e = !1) {
			S++, s.value = !1, c.value = !1, l.value = !1, i.value = null, a.value = null, o.value = [], u.value = !1, d.value = null, g.value = null, _.value = [], v.value = !1, te(), E("", ""), e && r.value?.open && r.value.close();
		}
		function ce() {
			l.value || (r.value?.close(), oe());
		}
		function le() {
			r.value?.open || oe();
		}
		function ue(e) {
			n.value = !!e.detail?.authenticated, n.value || oe(!0);
		}
		function de(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function L(e) {
			window.dispatchEvent(new CustomEvent("gfs:locale-request", { detail: { locale: e } }));
		}
		function R() {
			te();
		}
		function fe(e) {
			let t = e.detail;
			if (!n.value || !t || t.targetType !== "resource" && t.targetType !== "folder" || !Number.isSafeInteger(t.targetID) || t.targetID <= 0 || !(t.name === null || typeof t.name == "string" && t.name.length > 0)) return;
			oe(), i.value = {
				targetType: t.targetType,
				targetID: t.targetID,
				name: t.name
			}, T();
			let a = S;
			r.value?.showModal(), k(a), A(!1);
		}
		return Wn(() => {
			window.addEventListener("gfs:session", ue), window.addEventListener("gfs:locale", de), window.addEventListener("gfs:share-open", fe), window.addEventListener("pagehide", R), window.addEventListener("pageshow", R), n.value = document.getElementById("app-view")?.hidden === !1;
		}), Gn(() => {
			oe(!0), window.removeEventListener("gfs:session", ue), window.removeEventListener("gfs:locale", de), window.removeEventListener("gfs:share-open", fe), window.removeEventListener("pagehide", R), window.removeEventListener("pageshow", R);
		}), (e, n) => (Y(), X("dialog", {
			ref_key: "dialog",
			ref: r,
			class: "share-manager-dialog",
			"aria-labelledby": "share-manager-title",
			onClose: le,
			onCancel: n[8] ||= (e) => l.value && e.preventDefault()
		}, [
			Z("header", Rp, [Z("div", null, [
				Z("p", zp, z(C.value.sequence), 1),
				Z("h2", Bp, z(C.value.title), 1),
				i.value ? (Y(), X("p", Vp, [Z("strong", null, z(i.value.targetType === "resource" ? C.value.resource : C.value.folder), 1), oi(" " + z(i.value.name ?? C.value.root) + " / " + z(w(C.value.targetID, { id: i.value.targetID })), 1)])) : Q("", !0)
			]), Z("div", Hp, [Z("nav", {
				class: "language-switcher language-switcher-inline",
				"aria-label": t.value === "en" ? "Interface language" : "界面语言"
			}, [Z("button", {
				type: "button",
				"aria-pressed": t.value === "zh-CN",
				onClick: n[0] ||= (e) => L("zh-CN")
			}, "中文", 8, Wp), Z("button", {
				type: "button",
				"aria-pressed": t.value === "en",
				onClick: n[1] ||= (e) => L("en")
			}, "EN", 8, Gp)], 8, Up), Z("button", {
				class: "icon-button",
				type: "button",
				"aria-label": C.value.close,
				disabled: l.value,
				onClick: ce
			}, z(C.value.close), 9, Kp)])]),
			Z("section", qp, [
				Z("h3", Jp, z(C.value.createTitle), 1),
				a.value && !a.value.can_create_private_share ? (Y(), X("p", Yp, z(C.value.denied), 1)) : a.value && i.value?.targetType === "folder" && !a.value.can_share_folder ? (Y(), X("p", Xp, z(C.value.folderDenied), 1)) : Q("", !0),
				Z("form", {
					class: "share-manager-form",
					onSubmit: Na(M, ["prevent"])
				}, [
					Z("label", null, [Z("span", null, z(C.value.expiry), 1), K(Z("input", {
						"onUpdate:modelValue": n[2] ||= (e) => f.value = e,
						name: "share-expiry",
						type: "datetime-local",
						step: "1",
						required: ""
					}, null, 512), [[$, f.value]])]),
					Z("label", null, [
						Z("span", null, z(C.value.downloads), 1),
						K(Z("input", {
							"onUpdate:modelValue": n[3] ||= (e) => p.value = e,
							name: "share-max-downloads",
							type: "number",
							min: "1",
							max: a.value?.max_share_downloads || void 0,
							step: "1",
							inputmode: "numeric"
						}, null, 8, Zp), [[$, p.value]]),
						Z("small", null, z(a.value?.max_share_downloads ? w(C.value.limited, { max: a.value.max_share_downloads }) : C.value.unlimited), 1)
					]),
					Z("button", {
						class: "button button-primary",
						type: "submit",
						disabled: l.value || s.value || c.value || v.value || !a.value?.can_create_private_share || i.value?.targetType === "folder" && !a.value.can_share_folder
					}, z(l.value && !g.value ? C.value.creating : C.value.create), 9, Qp)
				], 32),
				b.value ? (Y(), X("p", {
					key: 2,
					class: se(["status-line", { error: y.value === "error" || y.value === "uncertain" }]),
					role: y.value === "error" ? "alert" : "status"
				}, z(b.value), 11, $p)) : Q("", !0),
				m.value ? (Y(), X("aside", {
					key: 3,
					ref_key: "capabilityPanel",
					ref: x,
					class: "share-manager-capability",
					tabindex: "-1",
					"aria-live": "polite"
				}, [
					Z("p", em, z(C.value.once), 1),
					h.value === "failed" ? (Y(), X("p", tm, z(t.value === "en" ? "Copy failed. Select the URL and copy manually." : "复制失败，请选中地址手动复制。"), 1)) : Q("", !0),
					Z("div", null, [
						Z("strong", null, z(C.value.detail), 1),
						Z("output", null, z(m.value.detail_url), 1),
						Z("button", {
							class: "button button-secondary",
							type: "button",
							onClick: n[4] ||= (e) => ie(m.value.detail_url, "detail")
						}, z(h.value === "detail" ? C.value.copied : C.value.copy), 1)
					]),
					m.value.download_url ? (Y(), X("div", nm, [
						Z("strong", null, z(C.value.direct), 1),
						Z("output", null, z(m.value.download_url), 1),
						Z("button", {
							class: "button button-secondary",
							type: "button",
							onClick: n[5] ||= (e) => ie(m.value.download_url, "download")
						}, z(h.value === "download" ? C.value.copied : C.value.copy), 1)
					])) : Q("", !0),
					Z("button", {
						class: "button button-quiet",
						type: "button",
						onClick: te
					}, z(C.value.dismiss), 1)
				], 512)) : Q("", !0)
			]),
			Z("section", rm, [
				Z("div", im, [Z("h3", am, z(C.value.issued), 1), Z("button", {
					class: "button button-quiet",
					type: "button",
					disabled: s.value || l.value,
					onClick: n[6] ||= (e) => A(!1)
				}, z(C.value.refresh), 9, om)]),
				s.value && !o.value.length ? (Y(), X("p", sm, z(C.value.loading), 1)) : o.value.length ? (Y(), X("ul", lm, [(Y(!0), X(J, null, q(o.value, (e) => (Y(), X("li", {
					key: e.id,
					class: se({ current: i.value && e.target_type === i.value.targetType && e.target_id === i.value.targetID })
				}, [
					Z("div", um, [
						Z("strong", null, z(w(C.value.share, { id: e.id })), 1),
						Z("span", null, z(ae(e)), 1),
						Z("span", {
							class: "share-manager-state",
							"data-state": e.status
						}, z(F(e.status)), 9, dm)
					]),
					Z("dl", null, [
						Z("div", null, [Z("dt", null, z(C.value.created), 1), Z("dd", null, z(I(e.created_at)), 1)]),
						Z("div", null, [Z("dt", null, z(C.value.expires), 1), Z("dd", null, z(I(e.expires_at)), 1)]),
						Z("div", null, [Z("dt", null, z(C.value.views), 1), Z("dd", null, z(e.page_views), 1)]),
						Z("div", null, [Z("dt", null, z(C.value.used), 1), Z("dd", null, z(e.consumed_downloads), 1)]),
						Z("div", null, [Z("dt", null, z(C.value.remaining), 1), Z("dd", null, z(e.remaining_downloads ?? C.value.unlimitedValue), 1)])
					]),
					e.status === "revoked" ? Q("", !0) : (Y(), X("button", {
						key: 0,
						class: "button button-danger",
						type: "button",
						disabled: l.value || s.value || _.value.includes(e.id),
						onClick: (t) => re(e)
					}, z(l.value && g.value === e.id ? C.value.revoking : g.value === e.id ? C.value.confirm : C.value.revoke), 9, fm))
				], 2))), 128))])) : (Y(), X("p", cm, z(C.value.empty), 1)),
				u.value ? (Y(), X("button", {
					key: 3,
					class: "button button-secondary share-manager-more",
					type: "button",
					disabled: s.value || l.value,
					onClick: n[7] ||= (e) => A(!0)
				}, z(C.value.more), 9, pm)) : Q("", !0)
			])
		], 544));
	}
}), hm = [
	"upload:file",
	"upload:image",
	"publish:public"
];
function gm(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function _m(e, t) {
	let n = [...t].sort(), r = Object.keys(e).sort();
	return r.length === n.length && r.every((e, t) => e === n[t]);
}
function vm(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function ym(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function bm(e) {
	return typeof e == "string" && e.trim() === e && e.length > 0 && [...e].length <= 255 && !/\p{Cc}/u.test(e);
}
function xm(e) {
	return Array.isArray(e) && e.length > 0 && e.length <= hm.length && e.every((e) => typeof e == "string" && hm.includes(e)) && new Set(e).size === e.length;
}
function Sm(e) {
	let t = gm(e);
	if (!t || !_m(t, [
		"id",
		"name",
		"scopes",
		"expires_at",
		"last_used_at",
		"revoked_at",
		"created_at"
	]) || !vm(t.id) || !bm(t.name) || !xm(t.scopes) || !ym(t.expires_at) || !(t.last_used_at === null || ym(t.last_used_at)) || !(t.revoked_at === null || ym(t.revoked_at)) || !ym(t.created_at)) throw Error("invalid token response");
	return t;
}
function Cm(e, t = null) {
	let n = gm(e);
	if (!n || !_m(n, [
		"tokens",
		"has_more",
		"next_before_id"
	]) || !Array.isArray(n.tokens) || typeof n.has_more != "boolean" || !(n.next_before_id === null || vm(n.next_before_id)) || n.has_more !== (n.next_before_id !== null)) throw Error("invalid token list response");
	let r = n.tokens.map(Sm);
	if (!(t === null || vm(t)) || r.some((e) => t !== null && e.id >= t) || new Set(r.map((e) => e.id)).size !== r.length || r.some((e, t) => t > 0 && e.id >= r[t - 1].id) || n.has_more && (r.length === 0 || n.next_before_id !== r.at(-1)?.id)) throw Error("invalid token list response");
	return {
		tokens: r,
		has_more: n.has_more,
		next_before_id: n.next_before_id
	};
}
function wm(e) {
	let t = gm(e);
	if (!t || !_m(t, ["token", "secret"]) || typeof t.secret != "string" || !/^gfp_v2_[A-Za-z0-9_-]{21}[AQgw]_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(t.secret)) throw Error("invalid token creation response");
	return {
		token: Sm(t.token),
		secret: t.secret
	};
}
function Tm(e, t) {
	let n = gm(e);
	if (!vm(t) || !n || !_m(n, ["revoked_token_id"]) || n.revoked_token_id !== t) throw Error("invalid token revocation response");
	return t;
}
// src/TokenPanel.vue?vue&type=script&setup=true&lang.ts
var Em = {
	class: "token-panel",
	"aria-labelledby": "token-title"
}, Dm = { class: "token-heading" }, Om = { class: "sequence" }, km = { id: "token-title" }, Am = ["disabled"], jm = ["placeholder"], Mm = ["value"], Nm = ["disabled"], Pm = {
	key: 0,
	class: "status-line error",
	role: "alert"
}, Fm = {
	id: "token-secret-title",
	class: "one-time-label"
}, Im = {
	key: 0,
	role: "alert"
}, Lm = { class: "token-actions" }, Rm = {
	key: 2,
	class: "status-line",
	role: "status"
}, zm = {
	key: 3,
	class: "token-empty"
}, Bm = {
	key: 4,
	class: "token-list",
	"aria-live": "polite"
}, Vm = { class: "token-name" }, Hm = ["data-state"], Um = { class: "token-scopes" }, Wm = ["disabled", "onClick"], Gm = ["disabled"], Km = /* @__PURE__ */ Pn({
	__name: "TokenPanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G(!1), o = /* @__PURE__ */ G([]), s = /* @__PURE__ */ G(!1), c = /* @__PURE__ */ G(null), l = /* @__PURE__ */ G(""), u = /* @__PURE__ */ G(""), d = /* @__PURE__ */ G(["upload:file"]), f = /* @__PURE__ */ G(""), p = /* @__PURE__ */ G(null), m = /* @__PURE__ */ G(null), h = /* @__PURE__ */ G(null), g = /* @__PURE__ */ G(null), _ = /* @__PURE__ */ G(null), v = 0, y = ji(() => t.value === "en" ? {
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
		function b(e) {
			let t = e.getTimezoneOffset() * 6e4;
			return new Date(e.getTime() - t).toISOString().slice(0, 16);
		}
		function x() {
			l.value = "", d.value = ["upload:file"], u.value = b(new Date(Date.now() + 2592e6));
		}
		function S() {
			f.value = "", p.value = null, m.value = null;
		}
		function C() {
			v++, r.value = !1, w(!1), a.value = !1, g.value = null, o.value = [], s.value = !1, c.value = null, h.value = null, S(), x();
		}
		function w(e) {
			i.value = e, window.dispatchEvent(new CustomEvent("gfs:token-busy", { detail: { busy: e } }));
		}
		function ee(e) {
			return typeof e == "object" && e && "code" in e && typeof e.code == "string" ? e.code : "";
		}
		async function T(e = !1) {
			if (!n.value || r.value || i.value) return;
			let t = v;
			r.value = !0, a.value = !1, g.value = null;
			try {
				let r = e ? c.value : null, i = Cm(await window.gfsTokenAPI.list(r), r);
				if (!n.value || t !== v) return;
				o.value = e ? [...o.value, ...i.tokens] : i.tokens, s.value = i.has_more, c.value = i.next_before_id;
			} catch {
				n.value && t === v && (a.value = !0);
			} finally {
				t === v && (r.value = !1);
			}
		}
		async function te() {
			if (!n.value || i.value || r.value) return;
			if (d.value.length === 0) {
				a.value = !0, g.value = "scope";
				return;
			}
			let e = new Date(u.value), t = Date.now();
			if (Number.isNaN(e.getTime()) || e.getTime() <= t || e.getTime() > t + 7776e6) {
				a.value = !0, g.value = "expiry";
				return;
			}
			let s = v;
			w(!0), a.value = !1, g.value = null, S();
			try {
				let t = wm(await window.gfsTokenAPI.create({
					name: l.value,
					scopes: d.value,
					expires_at: e.toISOString()
				}));
				if (!n.value || s !== v) return;
				o.value = [t.token, ...o.value.filter((e) => e.id !== t.token.id)], f.value = t.secret, p.value = t.token.id, x(), await tn(), _.value?.focus();
			} catch (e) {
				n.value && s === v && (a.value = !0), ee(e) === "permission_denied" && (g.value = "permission");
			} finally {
				s === v && w(!1);
			}
		}
		async function E(e) {
			if (e.revoked_at || i.value || r.value) return;
			if (h.value !== e.id) {
				h.value = e.id;
				return;
			}
			let t = v;
			w(!0), a.value = !1, g.value = null;
			let o = !1;
			try {
				if (Tm(await window.gfsTokenAPI.revoke(e.id), e.id), !n.value || t !== v) return;
				p.value === e.id && S(), h.value = null, o = !0;
			} catch {
				n.value && t === v && (a.value = !0);
			} finally {
				t === v && w(!1);
			}
			o && n.value && t === v && await T();
		}
		async function ne() {
			if (!f.value) return;
			let e = f.value, t = p.value, n = await Ko(e);
			f.value === e && p.value === t && (m.value = n);
		}
		function D(e) {
			return e.revoked_at ? y.value.revoked : Date.parse(e.expires_at) <= Date.now() ? y.value.expired : y.value.active;
		}
		function O(e) {
			return e ? new Date(e).toLocaleString(t.value) : y.value.neverUsed;
		}
		function k(e) {
			return e === "upload:file" ? y.value.uploadFile : e === "upload:image" ? y.value.uploadImage : y.value.publishPublic;
		}
		function A(e) {
			n.value = !!e.detail?.authenticated, C(), n.value && T();
		}
		function j(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function M() {
			S();
		}
		return Wn(() => {
			x(), window.addEventListener("gfs:session", A), window.addEventListener("gfs:locale", j), window.addEventListener("pagehide", M), window.addEventListener("pageshow", M), document.getElementById("app-view")?.hidden === !1 && (n.value = !0, T());
		}), Gn(() => {
			C(), window.removeEventListener("gfs:session", A), window.removeEventListener("gfs:locale", j), window.removeEventListener("pagehide", M), window.removeEventListener("pageshow", M);
		}), (e, n) => (Y(), X("section", Em, [
			Z("header", Dm, [Z("div", null, [
				Z("p", Om, z(y.value.sequence), 1),
				Z("h2", km, z(y.value.title), 1),
				Z("p", null, z(y.value.description), 1)
			]), Z("button", {
				class: "button button-quiet",
				type: "button",
				disabled: r.value || i.value,
				onClick: n[0] ||= (e) => T(!1)
			}, z(y.value.refresh), 9, Am)]),
			Z("form", {
				class: "token-form",
				onSubmit: Na(te, ["prevent"])
			}, [
				Z("label", null, [Z("span", null, z(y.value.name), 1), K(Z("input", {
					"onUpdate:modelValue": n[1] ||= (e) => l.value = e,
					name: "token-name",
					type: "text",
					maxlength: "255",
					placeholder: y.value.nameHint,
					required: ""
				}, null, 8, jm), [[
					$,
					l.value,
					void 0,
					{ trim: !0 }
				]])]),
				Z("label", null, [Z("span", null, z(y.value.expiry), 1), K(Z("input", {
					"onUpdate:modelValue": n[2] ||= (e) => u.value = e,
					name: "token-expiry",
					type: "datetime-local",
					required: ""
				}, null, 512), [[$, u.value]])]),
				Z("fieldset", null, [Z("legend", null, z(y.value.scopes), 1), (Y(!0), X(J, null, q(Rt(hm), (e) => (Y(), X("label", {
					key: e,
					class: "token-scope"
				}, [
					K(Z("input", {
						"onUpdate:modelValue": n[3] ||= (e) => d.value = e,
						type: "checkbox",
						value: e
					}, null, 8, Mm), [[wa, d.value]]),
					Z("span", null, z(k(e)), 1),
					Z("code", null, z(e), 1)
				]))), 128))]),
				Z("button", {
					class: "button button-primary",
					type: "submit",
					disabled: i.value || r.value
				}, z(i.value ? y.value.creating : y.value.create), 9, Nm)
			], 32),
			a.value ? (Y(), X("p", Pm, z(g.value === "permission" ? y.value.permission : g.value === "scope" ? y.value.scopeRequired : g.value === "expiry" ? y.value.expiryInvalid : y.value.error), 1)) : Q("", !0),
			f.value ? (Y(), X("aside", {
				key: 1,
				ref_key: "secretPanel",
				ref: _,
				class: "token-secret",
				"aria-labelledby": "token-secret-title",
				role: "status",
				"aria-live": "polite",
				tabindex: "-1"
			}, [Z("div", null, [
				Z("p", Fm, z(y.value.secretTitle), 1),
				Z("output", null, z(f.value), 1),
				m.value === !1 ? (Y(), X("p", Im, z(t.value === "en" ? "Copy failed. Select the token and copy manually." : "复制失败，请选中 Token 手动复制。"), 1)) : Q("", !0)
			]), Z("div", Lm, [Z("button", {
				class: "button button-secondary",
				type: "button",
				onClick: ne
			}, z(m.value ? y.value.copied : y.value.copy), 1), Z("button", {
				class: "button button-quiet",
				type: "button",
				onClick: S
			}, z(y.value.dismiss), 1)])], 512)) : Q("", !0),
			r.value && o.value.length === 0 ? (Y(), X("p", Rm, z(y.value.loading), 1)) : !r.value && o.value.length === 0 ? (Y(), X("p", zm, z(y.value.empty), 1)) : (Y(), X("ul", Bm, [(Y(!0), X(J, null, q(o.value, (e) => (Y(), X("li", { key: e.id }, [
				Z("div", Vm, [Z("strong", null, z(e.name), 1), Z("span", { "data-state": D(e) }, z(D(e)), 9, Hm)]),
				Z("div", Um, [(Y(!0), X(J, null, q(e.scopes, (e) => (Y(), X("code", { key: e }, z(e), 1))), 128))]),
				Z("dl", null, [
					Z("div", null, [Z("dt", null, z(y.value.created), 1), Z("dd", null, z(O(e.created_at)), 1)]),
					Z("div", null, [Z("dt", null, z(y.value.expires), 1), Z("dd", null, z(O(e.expires_at)), 1)]),
					Z("div", null, [Z("dt", null, z(y.value.lastUsed), 1), Z("dd", null, z(O(e.last_used_at)), 1)])
				]),
				e.revoked_at ? Q("", !0) : (Y(), X("button", {
					key: 0,
					class: "button button-quiet",
					type: "button",
					disabled: i.value || r.value,
					onClick: (t) => E(e)
				}, z(i.value && h.value === e.id ? y.value.revoking : h.value === e.id ? y.value.confirmRevoke : y.value.revoke), 9, Wm))
			]))), 128))])),
			s.value ? (Y(), X("button", {
				key: 5,
				class: "button button-secondary token-more",
				type: "button",
				disabled: r.value || i.value,
				onClick: n[4] ||= (e) => T(!0)
			}, z(y.value.loadMore), 9, Gm)) : Q("", !0)
		]));
	}
});
// src/uploads.ts
function qm(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function Jm(e, t) {
	let n = Object.keys(e).sort(), r = [...t].sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function Ym(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function Xm(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function Zm(e, t) {
	return typeof e == "string" && [...e].length <= t && !/\p{Cc}/u.test(e);
}
function Qm(e) {
	return Zm(e, 1024) && new TextEncoder().encode(e).length <= 1024 && e.trim() === e && !/[\\/]/.test(e);
}
function $m(e) {
	if (typeof e != "string") return !1;
	try {
		let t = new URL(e);
		return (t.protocol === "https:" || t.protocol === "http:") && t.username === "" && t.password === "";
	} catch {
		return !1;
	}
}
function eh(e, t, n, r = "file") {
	let i = qm(e), a = i && qm(i.resource), o = a?.tag_ids;
	if (!i || !Jm(i, ["resource"]) || !a || !Jm(a, [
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
	]) || !Ym(a.id) || !Ym(a.folder_id) || a.name !== t.name || !Qm(a.name) || !Zm(a.title, 255) || !Zm(a.description, 4096) || !Array.isArray(o) || o.length > 100 || o.some((e, t) => !Ym(e) || t > 0 && Number(e) <= Number(o[t - 1])) || a.type !== r || a.state !== "active" || !Number.isSafeInteger(a.size_bytes) || Number(a.size_bytes) < 0 || a.size_bytes !== t.size || !Xm(a.created_at) || !Xm(a.updated_at) || n !== void 0 && (a.folder_id !== n.folderID || a.title !== n.title || a.description !== n.description || o.length !== n.tagIDs.length || o.some((e, t) => e !== n.tagIDs[t]))) throw Error("invalid upload response");
	return a;
}
function th(e, t, n, r) {
	let i = qm(e);
	if (!i || !Jm(i, [
		"resource",
		"public_id",
		"url"
	]) || (r ? typeof i.public_id != "string" || !/^[A-Za-z0-9_-]{43}$/.test(i.public_id) || !$m(i.url) : i.public_id !== null || i.url !== null)) throw Error("invalid image upload response");
	return {
		resource: eh({ resource: i.resource }, t, n),
		public_id: i.public_id,
		url: i.url
	};
}
function nh(e) {
	let t = qm(e), n = (t && qm(t.payload))?.resource_id;
	return {
		status: t && Number.isInteger(t.status) ? Number(t.status) : 0,
		code: t && typeof t.code == "string" ? t.code : "",
		resourceID: t?.status === 500 && t.code === "commit_unknown" && Ym(n) ? n : null
	};
}
// src/UploadPanel.vue?vue&type=script&setup=true&lang.ts
var rh = {
	class: "upload-panel",
	"aria-labelledby": "upload-title"
}, ih = { class: "panel-heading" }, ah = { class: "sequence" }, oh = { id: "upload-title" }, sh = { class: "upload-work" }, ch = ["disabled"], lh = {
	key: 0,
	value: null
}, uh = ["value"], dh = { class: "upload-description" }, fh = { class: "upload-tags" }, ph = ["value"], mh = { class: "drop-copy" }, hh = ["aria-label", "disabled"], gh = ["disabled"], _h = { class: "upload-description" }, vh = ["disabled"], yh = ["disabled"], bh = {
	key: 0,
	class: "upload-queue-heading"
}, xh = ["disabled"], Sh = {
	key: 1,
	class: "upload-empty"
}, Ch = {
	key: 2,
	class: "upload-list",
	"aria-live": "polite"
}, wh = ["data-state"], Th = { class: "upload-file" }, Eh = ["value", "aria-label"], Dh = { class: "upload-result" }, Oh = {
	key: 1,
	class: "upload-error",
	role: "alert"
}, kh = { class: "upload-actions" }, Ah = ["onClick"], jh = ["onClick"], Mh = ["onClick"], Nh = {
	key: 2,
	class: "image-link-tools"
}, Ph = ["onClick"], Fh = { key: 0 }, Ih = {
	key: 0,
	role: "alert"
}, Lh = 2, Rh = /* @__PURE__ */ Pn({
	__name: "UploadPanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G([]), a = /* @__PURE__ */ G(null), o = /* @__PURE__ */ G(null), s = /* @__PURE__ */ G([]), c = /* @__PURE__ */ G([]), l = /* @__PURE__ */ G(""), u = /* @__PURE__ */ G(""), d = /* @__PURE__ */ G([]), f = /* @__PURE__ */ G(!1), p = /* @__PURE__ */ G("note.txt"), m = /* @__PURE__ */ G(""), h = 1, g = 0, _ = 0, v = !1, y = !1, b = /* @__PURE__ */ new Map(), x = ji(() => t.value === "en" ? {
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
		}), S = ji(() => i.value.some((e) => e.state === "queued" || e.state === "uploading" || e.state === "processing")), C = ji(() => i.value.some((e) => e.state === "succeeded" || e.state === "failed"));
		function w(e, t) {
			let n = e;
			for (let [e, r] of Object.entries(t)) n = n.replaceAll(`{${e}}`, String(r));
			return n;
		}
		function ee(e) {
			return e < 1024 ? `${e} B` : e < 1048576 ? `${(e / 1024).toFixed(1)} KiB` : e < 1073741824 ? `${(e / 1048576).toFixed(1)} MiB` : `${(e / 1073741824).toFixed(1)} GiB`;
		}
		function T() {
			window.dispatchEvent(new CustomEvent("gfs:upload-busy", { detail: { busy: S.value } }));
		}
		function te(e, t = !1) {
			if (!n.value || o.value === null) return;
			let r = {
				folderID: o.value,
				title: l.value,
				description: u.value,
				tagIDs: [...d.value].sort((e, t) => e - t)
			};
			for (let n of e) {
				let e = n.type.startsWith("image/") || /\.(?:jpe?g|png|gif|webp)$/i.test(n.name);
				i.value.push({
					id: h++,
					file: n,
					state: "queued",
					progress: 0,
					resourceID: null,
					errorCode: "",
					errorStatus: 0,
					metadata: {
						...r,
						tagIDs: [...r.tagIDs]
					},
					image: !t && e,
					text: t,
					imagePublish: !t && f.value && e,
					imageURL: null,
					copyState: ""
				});
			}
			k();
		}
		function E() {
			!S.value && n.value && o.value !== null && (!p.value.endsWith(".txt") || new TextEncoder().encode(m.value).length > 1 << 20 || (te([new File([m.value], p.value, { type: "text/plain" })], !0), m.value = ""));
		}
		function ne(e) {
			let t = e.target;
			t.files && te(t.files), t.value = "";
		}
		function D(e) {
			r.value = !1, e.dataTransfer?.files && te(e.dataTransfer.files);
		}
		function O(e) {
			if (!n.value || document.getElementById("app-view")?.hidden !== !1 || e.target instanceof Element && e.target.closest("input, textarea, select, [contenteditable]")) return;
			let t = [...e.clipboardData?.items ?? []].filter((e) => e.kind === "file" && e.type.startsWith("image/")).map((e) => e.getAsFile()).filter((e) => e !== null);
			t.length && (e.preventDefault(), te(t));
		}
		function k() {
			if (n.value) {
				for (; g < Lh;) {
					let e = i.value.find((e) => e.state === "queued");
					if (!e) break;
					A(e);
				}
				T(), g === 0 && !i.value.some((e) => e.state === "queued") && v && j();
			}
		}
		async function A(e) {
			let t = _;
			g++, e.state = "uploading", e.progress = 0, e.resourceID = null, e.errorCode = "", e.errorStatus = 0, T();
			try {
				let r = (n, r, i) => {
					t === _ && e.state === "uploading" && (e.progress = i && r > 0 ? Math.min(100, Math.round(n * 100 / r)) : null, e.progress === 100 && (e.state = "processing"));
				}, i = e.image ? window.gfsUploadAPI.uploadImage(e.file, e.metadata, e.imagePublish, r) : window.gfsUploadAPI.upload(e.file, e.metadata, r, e.text ? "text" : void 0);
				b.set(e.id, i.abort);
				let a = await i.promise, o = e.image ? th(a, e.file, e.metadata, e.imagePublish) : null, s = o ? o.resource : eh(a, e.file, e.metadata, e.text ? "text" : "file");
				if (t !== _ || !n.value) return;
				e.resourceID = s.id, e.progress = 100, e.state = "succeeded", e.imageURL = o?.url ?? null, v = !0;
			} catch (r) {
				if (t !== _ || !n.value) return;
				let i = nh(r);
				e.errorCode = i.code, e.errorStatus = i.status, e.resourceID = i.resourceID, e.state = i.code === "commit_unknown" || i.code === "response_contract_mismatch" || i.status === 0 || i.status >= 500 && i.status !== 507 ? "unknown" : "failed";
			} finally {
				b.delete(e.id), t === _ && (g--, k());
			}
		}
		async function j() {
			if (y || !n.value) return;
			let e = _, t = !1;
			y = !0, v = !1;
			try {
				await window.gfsUploadAPI.refreshResources();
			} catch {
				t = !0, v = !0;
			} finally {
				e === _ && (y = !1, !t && v && g === 0 && !i.value.some((e) => e.state === "queued") && j());
			}
		}
		function M(e) {
			e.state === "failed" && (e.state = "queued", e.progress = 0, k());
		}
		async function N(e) {
			if (e.state !== "unknown" || e.resourceID === null) return;
			let t = _;
			e.state = "checking";
			try {
				let r = eh(await window.gfsUploadAPI.recheck(e.resourceID), e.file, e.metadata, e.text ? "text" : "file");
				if (r.id !== e.resourceID) throw Error("wrong upload target");
				if (t !== _ || !n.value) return;
				e.resourceID = r.id, e.progress = 100, e.state = "succeeded", v = !0, k();
			} catch (r) {
				if (t !== _ || !n.value) return;
				let i = nh(r);
				e.errorCode = i.status === 404 ? "not_found" : i.code, e.errorStatus = i.status, e.state = "unknown";
			}
		}
		function P(e) {
			e.state !== "uploading" && e.state !== "processing" && e.state !== "queued" && e.state !== "checking" && (i.value = i.value.filter((t) => t.id !== e.id));
		}
		function re() {
			i.value = i.value.filter((e) => e.state !== "succeeded" && e.state !== "failed");
		}
		function ie(e) {
			return e.state === "uploading" ? e.progress === null ? x.value.uploading : `${x.value.uploading} ${e.progress}%` : e.state === "succeeded" && e.resourceID !== null ? `${x.value.succeeded} / ${w(x.value.resource, { id: e.resourceID })}` : x.value[e.state];
		}
		function F(e) {
			return e.state === "unknown" ? e.errorCode === "not_found" ? x.value.notFound : e.resourceID === null ? x.value.uncertainNoID : w(x.value.uncertain, { id: e.resourceID }) : e.errorCode === "permission_denied" ? x.value.permission : e.errorCode === "quota_exceeded" ? x.value.quota : e.errorCode === "invalid_request" ? e.errorStatus === 413 ? x.value.large : x.value.invalid : e.errorCode === "rate_limited" || e.errorStatus === 429 ? x.value.rate : e.errorCode === "insufficient_storage" || e.errorStatus === 507 ? x.value.storage : e.errorCode === "service_unavailable" || e.errorStatus === 503 ? x.value.unavailable : x.value.generic;
		}
		function I() {
			_++;
			for (let e of b.values()) e();
			b.clear(), g = 0, v = !1, y = !1, r.value = !1, i.value = [], o.value = null, s.value = [], c.value = [], l.value = "", u.value = "", d.value = [], f.value = !1, p.value = "note.txt", m.value = "", a.value && (a.value.value = ""), T();
		}
		function ae(e) {
			n.value = !!e.detail?.authenticated, I();
		}
		function oe(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function ce(e) {
			let t = e.detail;
			if (!t || !Number.isSafeInteger(t.folderID) || Number(t.folderID) <= 0 || !Array.isArray(t.folders) || !Array.isArray(t.tags)) return;
			s.value = t.folders, c.value = t.tags, o.value = Number(t.folderID);
			let n = new Set(c.value.map((e) => e.id));
			d.value = d.value.filter((e) => n.has(e));
		}
		function le(e) {
			e.persisted && (I(), location.reload());
		}
		return Wn(() => {
			window.addEventListener("gfs:session", ae), window.addEventListener("gfs:locale", oe), window.addEventListener("gfs:library-context", ce), window.addEventListener("pagehide", I), window.addEventListener("pageshow", le), document.addEventListener("paste", O), document.getElementById("app-view")?.hidden === !1 && (n.value = !0);
		}), Gn(() => {
			I(), window.removeEventListener("gfs:session", ae), window.removeEventListener("gfs:locale", oe), window.removeEventListener("gfs:library-context", ce), window.removeEventListener("pagehide", I), window.removeEventListener("pageshow", le), document.removeEventListener("paste", O);
		}), (e, t) => (Y(), X("section", rh, [
			t[11] ||= Z("div", {
				class: "panel-index",
				"aria-hidden": "true"
			}, "01", -1),
			Z("div", ih, [
				Z("p", ah, z(x.value.sequence), 1),
				Z("h2", oh, z(x.value.title), 1),
				Z("p", null, z(x.value.description), 1)
			]),
			Z("div", sh, [
				Z("fieldset", {
					class: "upload-metadata",
					disabled: S.value || o.value === null
				}, [
					Z("legend", null, z(x.value.metadata), 1),
					Z("label", null, [Z("span", null, z(x.value.target), 1), K(Z("select", { "onUpdate:modelValue": t[0] ||= (e) => o.value = e }, [o.value === null ? (Y(), X("option", lh, z(x.value.loadingFolders), 1)) : Q("", !0), (Y(!0), X(J, null, q(s.value, (e) => (Y(), X("option", {
						key: e.id,
						value: e.id
					}, z(e.name ?? "/"), 9, uh))), 128))], 512), [[
						Ea,
						o.value,
						void 0,
						{ number: !0 }
					]])]),
					Z("label", null, [Z("span", null, z(x.value.resourceTitle), 1), K(Z("input", {
						"onUpdate:modelValue": t[1] ||= (e) => l.value = e,
						type: "text",
						maxlength: "255"
					}, null, 512), [[$, l.value]])]),
					Z("label", dh, [Z("span", null, z(x.value.resourceDescription), 1), K(Z("textarea", {
						"onUpdate:modelValue": t[2] ||= (e) => u.value = e,
						maxlength: "4096",
						rows: "2"
					}, null, 512), [[$, u.value]])]),
					Z("label", null, [K(Z("input", {
						"onUpdate:modelValue": t[3] ||= (e) => f.value = e,
						type: "checkbox"
					}, null, 512), [[wa, f.value]]), oi(" " + z(x.value.publishImages), 1)]),
					Z("div", fh, [Z("span", null, z(x.value.tags), 1), (Y(!0), X(J, null, q(c.value, (e) => (Y(), X("label", { key: e.id }, [K(Z("input", {
						"onUpdate:modelValue": t[4] ||= (e) => d.value = e,
						type: "checkbox",
						value: e.id
					}, null, 8, ph), [[wa, d.value]]), oi(" " + z(e.name), 1)]))), 128))])
				], 8, ch),
				Z("label", {
					class: se(["drop-zone", { "drag-active": r.value }]),
					onDragenter: t[5] ||= Na((e) => r.value = !0, ["prevent"]),
					onDragover: t[6] ||= Na((e) => r.value = !0, ["prevent"]),
					onDragleave: t[7] ||= Na((e) => r.value = !1, ["prevent"]),
					onDrop: Na(D, ["prevent"])
				}, [
					t[10] ||= Z("span", {
						class: "drop-glyph",
						"aria-hidden": "true"
					}, "+", -1),
					Z("span", mh, [Z("strong", null, z(x.value.choose), 1), Z("span", null, z(x.value.paste), 1)]),
					Z("input", {
						ref_key: "input",
						ref: a,
						type: "file",
						multiple: "",
						"aria-label": x.value.choose,
						disabled: o.value === null,
						onChange: ne
					}, null, 40, hh)
				], 34),
				Z("form", {
					class: "upload-metadata",
					onSubmit: Na(E, ["prevent"])
				}, [
					Z("label", null, [Z("span", null, z(x.value.textName), 1), K(Z("input", {
						"onUpdate:modelValue": t[8] ||= (e) => p.value = e,
						type: "text",
						required: "",
						maxlength: "255",
						pattern: ".*\\.txt",
						disabled: S.value || o.value === null
					}, null, 8, gh), [[$, p.value]])]),
					Z("label", _h, [Z("span", null, z(x.value.textBody), 1), K(Z("textarea", {
						"onUpdate:modelValue": t[9] ||= (e) => m.value = e,
						rows: "4",
						maxlength: "1048576",
						disabled: S.value || o.value === null
					}, null, 8, vh), [[$, m.value]])]),
					Z("button", {
						class: "button button-secondary",
						type: "submit",
						disabled: S.value || o.value === null
					}, z(x.value.createText), 9, yh)
				], 32),
				i.value.length ? (Y(), X("header", bh, [Z("strong", null, z(x.value.queue), 1), C.value ? (Y(), X("button", {
					key: 0,
					class: "button button-quiet",
					type: "button",
					disabled: S.value,
					onClick: re
				}, z(x.value.clear), 9, xh)) : Q("", !0)])) : (Y(), X("p", Sh, z(x.value.empty), 1)),
				i.value.length ? (Y(), X("ul", Ch, [(Y(!0), X(J, null, q(i.value, (e) => (Y(), X("li", {
					key: e.id,
					"data-state": e.state
				}, [
					Z("div", Th, [Z("strong", null, z(e.file.name), 1), Z("span", null, z(ee(e.file.size)) + " / " + z(s.value.find((t) => t.id === e.metadata.folderID)?.name ?? "/"), 1)]),
					e.state === "uploading" || e.state === "processing" ? (Y(), X("progress", {
						key: 0,
						max: "100",
						value: e.progress ?? void 0,
						"aria-label": w(x.value.progress, { name: e.file.name })
					}, null, 8, Eh)) : Q("", !0),
					Z("p", Dh, z(ie(e)), 1),
					e.state === "failed" || e.state === "unknown" ? (Y(), X("p", Oh, z(F(e)), 1)) : Q("", !0),
					Z("div", kh, [
						e.state === "failed" ? (Y(), X("button", {
							key: 0,
							class: "button button-secondary",
							type: "button",
							onClick: (t) => M(e)
						}, z(x.value.retry), 9, Ah)) : Q("", !0),
						e.state === "unknown" && e.resourceID !== null ? (Y(), X("button", {
							key: 1,
							class: "button button-secondary",
							type: "button",
							onClick: (t) => N(e)
						}, z(x.value.recheck), 9, jh)) : Q("", !0),
						e.state === "succeeded" || e.state === "failed" || e.state === "unknown" ? (Y(), X("button", {
							key: 2,
							class: "button button-quiet",
							type: "button",
							onClick: (t) => P(e)
						}, z(x.value.remove), 9, Mh)) : Q("", !0)
					]),
					e.imageURL ? (Y(), X("div", Nh, [(Y(!0), X(J, null, q(Object.entries(Rt(qo)(e.imageURL, e.file.name)), (t) => (Y(), X("button", {
						key: t[0],
						class: "button button-quiet",
						type: "button",
						onClick: (n) => Rt(Ko)(t[1]).then((n) => e.copyState = n ? t[0] : "failed")
					}, [oi(z(t[0] === "url" ? x.value.copyURL : t[0] === "markdown" ? x.value.copyMarkdown : t[0] === "html" ? x.value.copyHTML : x.value.copyBBCode), 1), e.copyState === t[0] ? (Y(), X("span", Fh, " · " + z(x.value.copied), 1)) : Q("", !0)], 8, Ph))), 128)), e.copyState === "failed" ? (Y(), X("span", Ih, z(x.value.copyFailed), 1)) : Q("", !0)])) : Q("", !0),
					e.imageURL ? (Y(), Zr(Go, {
						key: 3,
						url: e.imageURL,
						label: x.value.qr
					}, null, 8, ["url", "label"])) : Q("", !0)
				], 8, wh))), 128))])) : Q("", !0)
			])
		]));
	}
}), zh = {
	class: "usage-panel",
	"aria-labelledby": "usage-title"
}, Bh = { class: "usage-heading" }, Vh = { class: "sequence" }, Hh = { id: "usage-title" }, Uh = ["disabled"], Wh = {
	key: 0,
	class: "status-line",
	role: "status"
}, Gh = {
	key: 1,
	class: "status-line error",
	role: "alert"
}, Kh = {
	key: 2,
	class: "usage-grid"
}, qh = { class: "usage-card" }, Jh = ["value"], Yh = { class: "usage-card" }, Xh = ["value"], Zh = { class: "usage-card usage-card-accent" }, Qh = /* @__PURE__ */ Pn({
	__name: "UsagePanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G(null), o = ji(() => t.value === "en" ? {
			eyebrow: "Account capacity",
			title: "Usage at a glance",
			refresh: "Refresh",
			loading: "Reading authoritative usage...",
			error: "Usage is unavailable.",
			storage: "Stored files",
			transfer: "Monthly transfer",
			bandwidth: "Download limit",
			unlimited: "Unlimited",
			reserved: "reserved",
			files: "files",
			noLimit: "No limit"
		} : {
			eyebrow: "账户容量",
			title: "用量概览",
			refresh: "刷新",
			loading: "正在读取权威用量...",
			error: "暂时无法读取用量。",
			storage: "已存文件",
			transfer: "本月流量",
			bandwidth: "下载限速",
			unlimited: "不限",
			reserved: "预留",
			files: "个文件",
			noLimit: "不限速"
		}), s = ji(() => a.value ? go(a.value.storage.committed_bytes, a.value.storage.reserved_bytes, a.value.storage.limit_bytes) : null), c = ji(() => a.value ? go(a.value.monthly_egress.committed_bytes, a.value.monthly_egress.reserved_bytes, a.value.monthly_egress.limit_bytes) : null), l = (e) => _o(e, t.value), u = (e) => e === 0 ? o.value.unlimited : l(e);
		async function d() {
			if (n.value && !r.value) {
				r.value = !0, i.value = !1;
				try {
					let e = await fetch("/api/v1/me/stats", {
						credentials: "same-origin",
						headers: { Accept: "application/json" }
					});
					if (!e.ok) throw Error("usage request failed");
					a.value = mo(await e.json());
				} catch {
					a.value = null, i.value = !0;
				} finally {
					r.value = !1;
				}
			}
		}
		function f(e) {
			n.value = !!e.detail?.authenticated, n.value ? d() : a.value = null;
		}
		function p(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function m() {
			d();
		}
		return Wn(() => {
			window.addEventListener("gfs:session", f), window.addEventListener("gfs:locale", p), window.addEventListener("gfs:resources-changed", m), document.getElementById("app-view")?.hidden === !1 && (n.value = !0, d());
		}), Gn(() => {
			window.removeEventListener("gfs:session", f), window.removeEventListener("gfs:locale", p), window.removeEventListener("gfs:resources-changed", m);
		}), (e, t) => (Y(), X("section", zh, [
			Z("header", Bh, [Z("div", null, [Z("p", Vh, z(o.value.eyebrow), 1), Z("h2", Hh, z(o.value.title), 1)]), Z("button", {
				class: "button button-quiet",
				type: "button",
				disabled: r.value,
				onClick: d
			}, z(o.value.refresh), 9, Uh)]),
			r.value && !a.value ? (Y(), X("p", Wh, z(o.value.loading), 1)) : Q("", !0),
			i.value ? (Y(), X("p", Gh, z(o.value.error), 1)) : Q("", !0),
			a.value ? (Y(), X("div", Kh, [
				Z("article", qh, [
					Z("h3", null, z(o.value.storage), 1),
					Z("strong", null, z(l(a.value.storage.committed_bytes)) + " / " + z(u(a.value.storage.limit_bytes)), 1),
					s.value === null ? Q("", !0) : (Y(), X("progress", {
						key: 0,
						value: s.value,
						max: "100"
					}, z(s.value) + "%", 9, Jh)),
					Z("p", null, z(a.value.storage.committed_count) + " " + z(o.value.files) + " · " + z(l(a.value.storage.reserved_bytes)) + " " + z(o.value.reserved), 1)
				]),
				Z("article", Yh, [
					Z("h3", null, z(o.value.transfer), 1),
					Z("strong", null, z(l(a.value.monthly_egress.committed_bytes)) + " / " + z(u(a.value.monthly_egress.limit_bytes)), 1),
					c.value === null ? Q("", !0) : (Y(), X("progress", {
						key: 0,
						value: c.value,
						max: "100"
					}, z(c.value) + "%", 9, Xh)),
					Z("p", null, z(l(a.value.monthly_egress.reserved_bytes)) + " " + z(o.value.reserved), 1)
				]),
				Z("article", Zh, [Z("h3", null, z(o.value.bandwidth), 1), Z("strong", null, z(a.value.effective_download_bandwidth_bps === 0 ? o.value.noLimit : l(a.value.effective_download_bandwidth_bps) + "/s"), 1)])
			])) : Q("", !0)
		]));
	}
}), $h = document.getElementById("upload-app"), eg = document.getElementById("auth-app");
eg && La(qa).mount(eg), window.dispatchEvent(new Event("gfs:auth-ready")), $h && La(Rh).mount($h);
var tg = document.getElementById("library-app");
tg && La(Df).mount(tg);
var ng = document.getElementById("usage-app");
ng && La(Qh).mount(ng);
var rg = document.getElementById("token-app");
rg && La(Km).mount(rg);
var ig = document.getElementById("recycle-app");
ig && La(Hf).mount(ig);
var ag = document.getElementById("share-app");
ag && La(mm).mount(ag);
var og = document.getElementById("admin-app");
og && La(ku).mount(og);
var sg = document.getElementById("public-app");
sg && /^\/s\/gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(location.pathname) ? La(Lp).mount(sg) : sg && (location.pathname === "/" || /^\/r\/[A-Za-z0-9_-]{43}$/.test(location.pathname)) && La(Ks).mount(sg);
