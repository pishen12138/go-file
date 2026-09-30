//#region node_modules/@vue/shared/dist/shared.esm-bundler.js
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
}, re = (e) => {
	let t = parseFloat(e);
	return isNaN(t) ? e : t;
}, N, ie = () => N ||= typeof globalThis < "u" ? globalThis : typeof self < "u" ? self : typeof window < "u" ? window : typeof global < "u" ? global : {};
function P(e) {
	if (d(e)) {
		let t = {};
		for (let n = 0; n < e.length; n++) {
			let r = e[n], i = g(r) ? se(r) : P(r);
			if (i) for (let e in i) t[e] = i[e];
		}
		return t;
	}
	if (g(e) || v(e)) return e;
}
var ae = /;(?![^(]*\))/g, oe = /:([^]+)/, F = /"(?:[^"\\]|\\[^])*"|'(?:[^'\\]|\\[^])*'|\\[^]|\/\*[^]*?\*\//g;
function se(e) {
	let t = {};
	return e.replace(F, (e) => e.startsWith("/*") ? "" : e).split(ae).forEach((e) => {
		if (e) {
			let n = e.split(oe);
			n.length > 1 && (t[n[0].trim()] = n[1].trim());
		}
	}), t;
}
function ce(e) {
	let t = "";
	if (g(e)) t = e;
	else if (d(e)) for (let n = 0; n < e.length; n++) {
		let r = ce(e[n]);
		r && (t += r + " ");
	}
	else if (v(e)) for (let n in e) e[n] && (t += n + " ");
	return t.trim();
}
var le = "itemscope,allowfullscreen,formnovalidate,ismap,nomodule,novalidate,readonly", I = /* @__PURE__ */ e(le);
le + "";
function ue(e) {
	return !!e || e === "";
}
function de(e, t, n) {
	if (e.length !== t.length) return !1;
	let r = !0;
	for (let i = 0; r && i < e.length; i++) r = he(e[i], t[i], n);
	return r;
}
function fe(e, t, n) {
	if (e.size !== t.size) return !1;
	let r = Array.from(t), i = new Uint8Array(r.length);
	for (let t of e) {
		let e = -1;
		for (let a = 0; a < r.length; a++) if (!i[a] && he(t, r[a], n)) {
			e = a;
			break;
		}
		if (e < 0) return !1;
		i[e] = 1;
	}
	return !0;
}
function pe(e, t, n) {
	let r = f(e), i = f(t);
	if (r || i || (r = p(e), i = p(t), r || i)) return r && i ? fe(e, t, n) : !1;
	if (Object.keys(e).length !== Object.keys(t).length) return !1;
	for (let r in e) {
		let i = e.hasOwnProperty(r), a = t.hasOwnProperty(r);
		if (i && !a || !i && a || !he(e[r], t[r], n)) return !1;
	}
	return String(e) === String(t);
}
function me(e, t, n, r) {
	n ||= [/* @__PURE__ */ new Map(), /* @__PURE__ */ new Map()];
	let [i, a] = n;
	if (i.has(e) || a.has(t)) return i.get(e) === t && a.get(t) === e;
	i.set(e, t), a.set(t, e);
	let o = r(e, t, n);
	return i.delete(e), a.delete(t), o;
}
function he(e, t, n) {
	if (e === t) return !0;
	let r = m(e), i = m(t);
	return r || i ? r && i ? e.getTime() === t.getTime() : !1 : (r = _(e), i = _(t), r || i ? e === t : (r = d(e), i = d(t), r || i ? r && i ? me(e, t, n, de) : !1 : (r = v(e), i = v(t), r || i ? !r || !i ? !1 : me(e, t, n, pe) : String(e) === String(t))));
}
function ge(e, t) {
	return e.findIndex((e) => he(e, t));
}
var L = (e) => !!(e && e.__v_isRef === !0), R = (e) => g(e) ? e : e == null ? "" : d(e) || v(e) && (e.toString === b || !h(e.toString)) ? L(e) ? R(e.value) : JSON.stringify(e, _e, 2) : String(e), _e = (e, t) => L(t) ? _e(e, t.value) : f(t) ? { [`Map(${t.size})`]: [...t.entries()].reduce((e, [t, n], r) => (e[ve(t, r) + " =>"] = n, e), {}) } : p(t) ? { [`Set(${t.size})`]: [...t.values()].map((e) => ve(e)) } : _(t) ? ve(t) : v(t) && !d(t) && !C(t) ? String(t) : t, ve = (e, t = "") => _(e) ? `Symbol(${e.description ?? t})` : e, z, ye = class {
	constructor(e = !1) {
		this.detached = e, this._active = !0, this._on = 0, this.effects = [], this.cleanups = [], this._isPaused = !1, this._warnOnRun = !0, this.__v_skip = !0, !e && z && (z.active ? (this.parent = z, this.index = (z.scopes || (z.scopes = [])).push(this) - 1) : (this._active = !1, this._warnOnRun = !1));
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
			let t = z;
			try {
				return z = this, e();
			} finally {
				z = t;
			}
		}
	}
	on() {
		++this._on === 1 && (this.prevScope = z, z = this);
	}
	off() {
		if (this._on > 0 && --this._on === 0) {
			if (z === this) z = this.prevScope;
			else {
				let e = z;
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
}, B, V = /* @__PURE__ */ new WeakSet(), be = class {
	constructor(e) {
		this.fn = e, this.deps = void 0, this.depsTail = void 0, this.flags = 5, this.next = void 0, this.cleanup = void 0, this.scheduler = void 0, z && (z.active ? z.effects.push(this) : this.flags &= -2);
	}
	pause() {
		this.flags |= 64;
	}
	resume() {
		this.flags & 64 && (this.flags &= -65, V.has(this) && (V.delete(this), this.trigger()));
	}
	notify() {
		this.flags & 2 && !(this.flags & 32) || this.flags & 8 || Se(this);
	}
	run() {
		if (!(this.flags & 1)) return this.fn();
		this.flags |= 2, Fe(this), Te(this);
		let e = B, t = je;
		B = this, je = !0;
		try {
			return this.fn();
		} finally {
			Ee(this), B = e, je = t, this.flags &= -3;
		}
	}
	stop() {
		if (this.flags & 1) {
			for (let e = this.deps; e; e = e.nextDep) ke(e);
			this.deps = this.depsTail = void 0, Fe(this), this.onStop && this.onStop(), this.flags &= -2;
		}
	}
	trigger() {
		this.flags & 64 ? V.add(this) : this.scheduler ? this.scheduler() : this.runIfDirty();
	}
	runIfDirty() {
		De(this) && this.run();
	}
	get dirty() {
		return De(this);
	}
}, xe = 0, H, U;
function Se(e, t = !1) {
	if (e.flags |= 8, t) {
		e.next = U, U = e;
		return;
	}
	e.next = H, H = e;
}
function Ce() {
	xe++;
}
function we() {
	if (--xe > 0) return;
	if (U) {
		let e = U;
		for (U = void 0; e;) {
			let t = e.next;
			e.next = void 0, e.flags &= -9, e = t;
		}
	}
	let e;
	for (; H;) {
		let t = H;
		for (H = void 0; t;) {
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
function Te(e) {
	for (let t = e.deps; t; t = t.nextDep) t.version = -1, t.prevActiveLink = t.dep.activeLink, t.dep.activeLink = t;
}
function Ee(e) {
	let t, n = e.depsTail, r = n;
	for (; r;) {
		let e = r.prevDep;
		r.version === -1 ? (r === n && (n = e), ke(r), Ae(r)) : t = r, r.dep.activeLink = r.prevActiveLink, r.prevActiveLink = void 0, r = e;
	}
	e.deps = t, e.depsTail = n;
}
function De(e) {
	for (let t = e.deps; t; t = t.nextDep) if (t.dep.version !== t.version || t.dep.computed && (Oe(t.dep.computed) || t.dep.version !== t.version)) return !0;
	return !!e._dirty;
}
function Oe(e) {
	if (e.flags & 4 && !(e.flags & 16) || (e.flags &= -17, e.globalVersion === Ie) || (e.globalVersion = Ie, !e.isSSR && e.flags & 128 && (!e.deps && !e._dirty || !De(e)))) return;
	e.flags |= 2;
	let t = e.dep, n = B, r = je;
	B = e, je = !0;
	try {
		Te(e);
		let n = e.fn(e._value);
		(t.version === 0 || A(n, e._value)) && (e.flags |= 128, e._value = n, t.version++);
	} catch (e) {
		throw t.version++, e;
	} finally {
		B = n, je = r, Ee(e), e.flags &= -3;
	}
}
function ke(e, t = !1) {
	let { dep: n, prevSub: r, nextSub: i } = e;
	if (r && (r.nextSub = i, e.prevSub = void 0), i && (i.prevSub = r, e.nextSub = void 0), n.subs === e && (n.subs = r, !r && n.computed)) {
		n.computed.flags &= -5;
		for (let e = n.computed.deps; e; e = e.nextDep) ke(e, !0);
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
function Fe(e) {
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
var Ie = 0, Le = class {
	constructor(e, t) {
		this.sub = e, this.dep = t, this.version = t.version, this.nextDep = this.prevDep = this.nextSub = this.prevSub = this.prevActiveLink = void 0;
	}
}, Re = class {
	constructor(e) {
		this.computed = e, this.version = 0, this.activeLink = void 0, this.subs = void 0, this.map = void 0, this.key = void 0, this.sc = 0, this.__v_skip = !0;
	}
	track(e) {
		if (!B || !je || B === this.computed) return;
		let t = this.activeLink;
		if (t === void 0 || t.sub !== B) t = this.activeLink = new Le(B, this), B.deps ? (t.prevDep = B.depsTail, B.depsTail.nextDep = t, B.depsTail = t) : B.deps = B.depsTail = t, ze(t);
		else if (t.version === -1 && (t.version = this.version, t.nextDep)) {
			let e = t.nextDep;
			e.prevDep = t.prevDep, t.prevDep && (t.prevDep.nextDep = e), t.prevDep = B.depsTail, t.nextDep = void 0, B.depsTail.nextDep = t, B.depsTail = t, B.deps === t && (B.deps = e);
		}
		return t;
	}
	trigger(e) {
		this.version++, Ie++, this.notify(e);
	}
	notify(e) {
		Ce();
		try {
			for (let e = this.subs; e; e = e.prevSub) e.sub.notify() && e.sub.dep.notify();
		} finally {
			we();
		}
	}
};
function ze(e) {
	if (e.dep.sc++, e.sub.flags & 4) {
		let t = e.dep.computed;
		if (t && !e.dep.subs) {
			t.flags |= 20;
			for (let e = t.deps; e; e = e.nextDep) ze(e);
		}
		let n = e.dep.subs;
		n !== e && (e.prevSub = n, n && (n.nextSub = e)), e.dep.subs = e;
	}
}
var Be = /* @__PURE__ */ new WeakMap(), Ve = /* @__PURE__ */ Symbol(""), He = /* @__PURE__ */ Symbol(""), Ue = /* @__PURE__ */ Symbol("");
function We(e, t, n) {
	if (je && B) {
		let t = Be.get(e);
		t || Be.set(e, t = /* @__PURE__ */ new Map());
		let r = t.get(n);
		r || (t.set(n, r = new Re()), r.map = t, r.key = n), r.track();
	}
}
function Ge(e, t, n, r, i, a) {
	let o = Be.get(e);
	if (!o) {
		Ie++;
		return;
	}
	let s = (e) => {
		e && e.trigger();
	};
	if (Ce(), t === "clear") o.forEach(s);
	else {
		let i = d(e), a = i && w(n);
		if (i && n === "length") {
			let e = Number(r);
			o.forEach((t, n) => {
				(n === "length" || n === Ue || !_(n) && n >= e) && s(t);
			});
		} else switch ((n !== void 0 || o.has(void 0)) && s(o.get(n)), a && s(o.get(Ue)), t) {
			case "add":
				i ? a && s(o.get("length")) : (s(o.get(Ve)), f(e) && s(o.get(He)));
				break;
			case "delete":
				i || (s(o.get(Ve)), f(e) && s(o.get(He)));
				break;
			case "set": f(e) && s(o.get(Ve));
		}
	}
	we();
}
function Ke(e) {
	let t = /* @__PURE__ */ W(e);
	return t === e || (We(t, "iterate", Ue), /* @__PURE__ */ jt(e)) ? t : /* @__PURE__ */ At(e) ? /* @__PURE__ */ kt(e) ? t.map((e) => Ft(Pt(e))) : t.map(Ft) : t.map(Pt);
}
function qe(e) {
	return We(e = /* @__PURE__ */ W(e), "iterate", Ue), e;
}
function Je(e, t) {
	return /* @__PURE__ */ At(e) ? Ft(/* @__PURE__ */ kt(e) ? Pt(t) : t) : Pt(t);
}
var Ye = {
	__proto__: null,
	[Symbol.iterator]() {
		return Xe(this, Symbol.iterator, (e) => Je(this, e));
	},
	concat(...e) {
		return Ke(this).concat(...e.map((e) => d(e) ? Ke(e) : e));
	},
	entries() {
		return Xe(this, "entries", (e) => (e[1] = Je(this, e[1]), e));
	},
	every(e, t) {
		return Qe(this, "every", e, t, void 0, arguments);
	},
	filter(e, t) {
		return Qe(this, "filter", e, t, (e) => e.map((e) => Je(this, e)), arguments);
	},
	find(e, t) {
		return Qe(this, "find", e, t, (e) => Je(this, e), arguments);
	},
	findIndex(e, t) {
		return Qe(this, "findIndex", e, t, void 0, arguments);
	},
	findLast(e, t) {
		return Qe(this, "findLast", e, t, (e) => Je(this, e), arguments);
	},
	findLastIndex(e, t) {
		return Qe(this, "findLastIndex", e, t, void 0, arguments);
	},
	forEach(e, t) {
		return Qe(this, "forEach", e, t, void 0, arguments);
	},
	includes(...e) {
		return et(this, "includes", e);
	},
	indexOf(...e) {
		return et(this, "indexOf", e);
	},
	join(e) {
		return Ke(this).join(e);
	},
	lastIndexOf(...e) {
		return et(this, "lastIndexOf", e);
	},
	map(e, t) {
		return Qe(this, "map", e, t, void 0, arguments);
	},
	pop() {
		return tt(this, "pop");
	},
	push(...e) {
		return tt(this, "push", e);
	},
	reduce(e, ...t) {
		return $e(this, "reduce", e, t);
	},
	reduceRight(e, ...t) {
		return $e(this, "reduceRight", e, t);
	},
	shift() {
		return tt(this, "shift");
	},
	some(e, t) {
		return Qe(this, "some", e, t, void 0, arguments);
	},
	splice(...e) {
		return tt(this, "splice", e);
	},
	toReversed() {
		return Ke(this).toReversed();
	},
	toSorted(e) {
		return Ke(this).toSorted(e);
	},
	toSpliced(...e) {
		return Ke(this).toSpliced(...e);
	},
	unshift(...e) {
		return tt(this, "unshift", e);
	},
	values() {
		return Xe(this, "values", (e) => Je(this, e));
	}
};
function Xe(e, t, n) {
	let r = qe(e), i = r[t]();
	return r !== e && !/* @__PURE__ */ jt(e) && (i._next = i.next, i.next = () => {
		let e = i._next();
		return e.done || (e.value = n(e.value)), e;
	}), i;
}
var Ze = Array.prototype;
function Qe(e, t, n, r, i, a) {
	let o = qe(e), s = o !== e && !/* @__PURE__ */ jt(e), c = o[t];
	if (c !== Ze[t]) {
		let t = c.apply(e, a);
		return s ? Pt(t) : t;
	}
	let l = n;
	o !== e && (s ? l = function(t, r) {
		return n.call(this, Je(e, t), r, e);
	} : n.length > 2 && (l = function(t, r) {
		return n.call(this, t, r, e);
	}));
	let u = c.call(o, l, r);
	return s && i ? i(u) : u;
}
function $e(e, t, n, r) {
	let i = qe(e), a = i !== e && !/* @__PURE__ */ jt(e), o = n, s = !1;
	i !== e && (a ? (s = r.length === 0, o = function(t, r, i) {
		return s && (s = !1, t = Je(e, t)), n.call(this, t, Je(e, r), i, e);
	}) : n.length > 3 && (o = function(t, r, i) {
		return n.call(this, t, r, i, e);
	}));
	let c = i[t](o, ...r);
	return s ? Je(e, c) : c;
}
function et(e, t, n) {
	let r = /* @__PURE__ */ W(e);
	We(r, "iterate", Ue);
	let i = r[t](...n);
	return (i === -1 || i === !1) && /* @__PURE__ */ Mt(n[0]) ? (n[0] = /* @__PURE__ */ W(n[0]), r[t](...n)) : i;
}
function tt(e, t, n = []) {
	Ne(), Ce();
	let r = (/* @__PURE__ */ W(e))[t].apply(e, n);
	return we(), Pe(), r;
}
var nt = /* @__PURE__ */ e("__proto__,__v_isRef,__isVue"), rt = new Set(/* @__PURE__ */ Object.getOwnPropertyNames(Symbol).filter((e) => e !== "arguments" && e !== "caller").map((e) => Symbol[e]).filter(_));
function it(e) {
	_(e) || (e = String(e));
	let t = /* @__PURE__ */ W(this);
	return We(t, "has", e), t.hasOwnProperty(e);
}
var at = class {
	constructor(e = !1, t = !1) {
		this._isReadonly = e, this._isShallow = t;
	}
	get(e, t, n) {
		if (t === "__v_skip") return e.__v_skip;
		let r = this._isReadonly, i = this._isShallow;
		if (t === "__v_isReactive") return !r;
		if (t === "__v_isReadonly") return r;
		if (t === "__v_isShallow") return i;
		if (t === "__v_raw") return n === (r ? i ? Ct : St : i ? xt : bt).get(e) || Object.getPrototypeOf(e) === Object.getPrototypeOf(n) ? e : void 0;
		let a = d(e);
		if (!r) {
			let e;
			if (a && (e = Ye[t])) return e;
			if (t === "hasOwnProperty") return it;
		}
		let o = Reflect.get(e, t, /* @__PURE__ */ It(e) ? e : n);
		if ((_(t) ? rt.has(t) : nt(t)) || (r || We(e, "get", t), i)) return o;
		if (/* @__PURE__ */ It(o)) {
			let e = a && w(t) ? o : o.value;
			return r && v(e) ? /* @__PURE__ */ Dt(e) : e;
		}
		return v(o) ? r ? /* @__PURE__ */ Dt(o) : /* @__PURE__ */ Tt(o) : o;
	}
}, ot = class extends at {
	constructor(e = !1) {
		super(!1, e);
	}
	set(e, t, n, r) {
		let i = e[t], a = d(e) && w(t);
		if (!this._isShallow) {
			let e = /* @__PURE__ */ At(i);
			if (!/* @__PURE__ */ jt(n) && !/* @__PURE__ */ At(n) && (i = /* @__PURE__ */ W(i), n = /* @__PURE__ */ W(n)), !a && /* @__PURE__ */ It(i) && !/* @__PURE__ */ It(n)) return e || (i.value = n), !0;
		}
		let o = a ? Number(t) < e.length : u(e, t), s = Reflect.set(e, t, n, /* @__PURE__ */ It(e) ? e : r);
		return e === /* @__PURE__ */ W(r) && s && (o ? A(n, i) && Ge(e, "set", t, n, i) : Ge(e, "add", t, n)), s;
	}
	deleteProperty(e, t) {
		let n = u(e, t), r = e[t], i = Reflect.deleteProperty(e, t);
		return i && n && Ge(e, "delete", t, void 0, r), i;
	}
	has(e, t) {
		let n = Reflect.has(e, t);
		return (!_(t) || !rt.has(t)) && We(e, "has", t), n;
	}
	ownKeys(e) {
		return We(e, "iterate", d(e) ? "length" : Ve), Reflect.ownKeys(e);
	}
}, st = class extends at {
	constructor(e = !1) {
		super(!0, e);
	}
	set(e, t) {
		return !0;
	}
	deleteProperty(e, t) {
		return !0;
	}
}, ct = /* @__PURE__ */ new ot(), lt = /* @__PURE__ */ new st(), ut = /* @__PURE__ */ new ot(!0), dt = (e) => e, ft = (e) => Reflect.getPrototypeOf(e);
function pt(e, t, n) {
	return function(...r) {
		let i = this.__v_raw, a = /* @__PURE__ */ W(i), o = f(a), c = e === "entries" || e === Symbol.iterator && o, l = e === "keys" && o, u = i[e](...r), d = n ? dt : t ? Ft : Pt;
		return !t && We(a, "iterate", l ? He : Ve), s(Object.create(u), { next() {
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
function mt(e) {
	return function(...t) {
		return e === "delete" ? !1 : e === "clear" ? void 0 : this;
	};
}
function ht(e, t) {
	let n = {
		get(n) {
			let r = this.__v_raw, i = /* @__PURE__ */ W(r), a = /* @__PURE__ */ W(n);
			e || (A(n, a) && We(i, "get", n), We(i, "get", a));
			let { has: o } = ft(i), s = t ? dt : e ? Ft : Pt;
			if (o.call(i, n)) return s(r.get(n));
			if (o.call(i, a)) return s(r.get(a));
			r !== i && r.get(n);
		},
		get size() {
			let t = this.__v_raw;
			return !e && We(/* @__PURE__ */ W(t), "iterate", Ve), t.size;
		},
		has(t) {
			let n = this.__v_raw, r = /* @__PURE__ */ W(n), i = /* @__PURE__ */ W(t);
			return e || (A(t, i) && We(r, "has", t), We(r, "has", i)), t === i ? n.has(t) : n.has(t) || n.has(i);
		},
		forEach(n, r) {
			let i = this, a = i.__v_raw, o = /* @__PURE__ */ W(a), s = t ? dt : e ? Ft : Pt;
			return !e && We(o, "iterate", Ve), a.forEach((e, t) => n.call(r, s(e), s(t), i));
		}
	};
	return s(n, e ? {
		add: mt("add"),
		set: mt("set"),
		delete: mt("delete"),
		clear: mt("clear")
	} : {
		add(e) {
			let n = /* @__PURE__ */ W(this), r = ft(n), i = /* @__PURE__ */ W(e), a = !t && !/* @__PURE__ */ jt(e) && !/* @__PURE__ */ At(e) ? i : e;
			return r.has.call(n, a) || A(e, a) && r.has.call(n, e) || A(i, a) && r.has.call(n, i) || (n.add(a), Ge(n, "add", a, a)), this;
		},
		set(e, n) {
			!t && !/* @__PURE__ */ jt(n) && !/* @__PURE__ */ At(n) && (n = /* @__PURE__ */ W(n));
			let r = /* @__PURE__ */ W(this), { has: i, get: a } = ft(r), o = i.call(r, e);
			o ||= (e = /* @__PURE__ */ W(e), i.call(r, e));
			let s = a.call(r, e);
			return r.set(e, n), o ? A(n, s) && Ge(r, "set", e, n, s) : Ge(r, "add", e, n), this;
		},
		delete(e) {
			let t = /* @__PURE__ */ W(this), { has: n, get: r } = ft(t), i = n.call(t, e);
			i ||= (e = /* @__PURE__ */ W(e), n.call(t, e));
			let a = r ? r.call(t, e) : void 0, o = t.delete(e);
			return i && Ge(t, "delete", e, void 0, a), o;
		},
		clear() {
			let e = /* @__PURE__ */ W(this), t = e.size !== 0, n = e.clear();
			return t && Ge(e, "clear", void 0, void 0, void 0), n;
		}
	}), [
		"keys",
		"values",
		"entries",
		Symbol.iterator
	].forEach((r) => {
		n[r] = pt(r, e, t);
	}), n;
}
function gt(e, t) {
	let n = ht(e, t);
	return (t, r, i) => r === "__v_isReactive" ? !e : r === "__v_isReadonly" ? e : r === "__v_raw" ? t : Reflect.get(u(n, r) && r in t ? n : t, r, i);
}
var _t = { get: /* @__PURE__ */ gt(!1, !1) }, vt = { get: /* @__PURE__ */ gt(!1, !0) }, yt = { get: /* @__PURE__ */ gt(!0, !1) }, bt = /* @__PURE__ */ new WeakMap(), xt = /* @__PURE__ */ new WeakMap(), St = /* @__PURE__ */ new WeakMap(), Ct = /* @__PURE__ */ new WeakMap();
function wt(e) {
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
function Tt(e) {
	return /* @__PURE__ */ At(e) ? e : Ot(e, !1, ct, _t, bt);
}
// @__NO_SIDE_EFFECTS__
function Et(e) {
	return Ot(e, !1, ut, vt, xt);
}
// @__NO_SIDE_EFFECTS__
function Dt(e) {
	return Ot(e, !0, lt, yt, St);
}
function Ot(e, t, n, r, i) {
	if (!v(e) || e.__v_raw && !(t && e.__v_isReactive) || e.__v_skip || !Object.isExtensible(e)) return e;
	let a = i.get(e);
	if (a) return a;
	let o = wt(S(e));
	if (o === 0) return e;
	let s = new Proxy(e, o === 2 ? r : n);
	return i.set(e, s), s;
}
// @__NO_SIDE_EFFECTS__
function kt(e) {
	return /* @__PURE__ */ At(e) ? /* @__PURE__ */ kt(e.__v_raw) : !!(e && e.__v_isReactive);
}
// @__NO_SIDE_EFFECTS__
function At(e) {
	return !!(e && e.__v_isReadonly);
}
// @__NO_SIDE_EFFECTS__
function jt(e) {
	return !!(e && e.__v_isShallow);
}
// @__NO_SIDE_EFFECTS__
function Mt(e) {
	return e ? !!e.__v_raw : !1;
}
// @__NO_SIDE_EFFECTS__
function W(e) {
	let t = e && e.__v_raw;
	return t ? /* @__PURE__ */ W(t) : e;
}
function Nt(e) {
	return !u(e, "__v_skip") && Object.isExtensible(e) && M(e, "__v_skip", !0), e;
}
var Pt = (e) => v(e) ? /* @__PURE__ */ Tt(e) : e, Ft = (e) => v(e) ? /* @__PURE__ */ Dt(e) : e;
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
		this.dep = new Re(), this.__v_isRef = !0, this.__v_isShallow = !1, this._rawValue = t ? e : /* @__PURE__ */ W(e), this._value = t ? e : Pt(e), this.__v_isShallow = t;
	}
	get value() {
		return this.dep.track(), this._value;
	}
	set value(e) {
		let t = this._rawValue, n = this.__v_isShallow || /* @__PURE__ */ jt(e) || /* @__PURE__ */ At(e);
		e = n ? e : /* @__PURE__ */ W(e), A(e, t) && (this._rawValue = e, this._value = n ? e : Pt(e), this.dep.trigger());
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
	return /* @__PURE__ */ kt(e) ? e : new Proxy(e, Bt);
}
var Ht = class {
	constructor(e, t, n) {
		this.fn = e, this.setter = t, this._value = void 0, this.dep = new Re(this), this.__v_isRef = !0, this.deps = void 0, this.depsTail = void 0, this.flags = 16, this.globalVersion = Ie - 1, this.next = void 0, this.effect = this, this.__v_isReadonly = !t, this.isSSR = n;
	}
	notify() {
		if (this.flags |= 16, !(this.flags & 8) && B !== this) return Se(this, !0), !0;
	}
	get value() {
		let e = this.dep.track();
		return Oe(this), e && (e.version = this.dep.version), this._value;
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
function Wt(e, t = Infinity, n) {
	if (t <= 0 || !v(e) || e.__v_skip || (n ||= /* @__PURE__ */ new Map(), (n.get(e) || 0) >= t)) return e;
	if (n.set(e, t), t--, /* @__PURE__ */ It(e)) Wt(e.value, t, n);
	else if (d(e)) for (let r = 0; r < e.length; r++) Wt(e[r], t, n);
	else if (p(e) || f(e)) e.forEach((e) => {
		Wt(e, t, n);
	});
	else if (C(e)) {
		for (let r in e) Wt(e[r], t, n);
		for (let r of Object.getOwnPropertySymbols(e)) Object.prototype.propertyIsEnumerable.call(e, r) && Wt(e[r], t, n);
	}
	return e;
}
//#endregion
//#region node_modules/@vue/runtime-core/dist/runtime-core.esm-bundler.js
function Gt(e, t, n, r) {
	try {
		return r ? e(...r) : e();
	} catch (e) {
		qt(e, t, n);
	}
}
function Kt(e, t, n, r) {
	if (h(e)) {
		let i = Gt(e, t, n, r);
		return i && y(i) && i.catch((e) => {
			qt(e, t, n);
		}), i;
	}
	if (d(e)) {
		let i = [];
		for (let a = 0; a < e.length; a++) i.push(Kt(e[a], t, n, r));
		return i;
	}
}
function qt(e, n, r, i = !0) {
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
			Ne(), Gt(o, null, 10, [
				e,
				i,
				a
			]), Pe();
			return;
		}
	}
	Jt(e, r, a, i, s);
}
function Jt(e, t, n, r = !0, i = !1) {
	if (i) throw e;
	console.error(e);
}
var Yt = [], Xt = -1, Zt = [], Qt = null, $t = 0, en = /* @__PURE__ */ Promise.resolve(), tn = null;
function nn(e) {
	let t = tn || en;
	return e ? t.then(this ? e.bind(this) : e) : t;
}
function rn(e) {
	let t = Xt + 1, n = Yt.length;
	for (; t < n;) {
		let r = t + n >>> 1, i = Yt[r], a = un(i);
		a < e || a === e && i.flags & 2 ? t = r + 1 : n = r;
	}
	return t;
}
function an(e) {
	if (!(e.flags & 1)) {
		let t = un(e), n = Yt[Yt.length - 1];
		!n || !(e.flags & 2) && t >= un(n) ? Yt.push(e) : Yt.splice(rn(t), 0, e), e.flags |= 1, on();
	}
}
function on() {
	tn ||= en.then(dn);
}
function sn(e) {
	if (!d(e)) Qt && e.id === -1 ? Qt.splice($t + 1, 0, e) : e.flags & 1 || (Zt.push(e), e.flags |= 1);
	else for (let t = 0; t < e.length; t++) Zt.push(e[t]);
	on();
}
function cn(e, t, n = Xt + 1) {
	for (; n < Yt.length; n++) {
		let t = Yt[n];
		if (t && t.flags & 2) {
			if (e && t.id !== e.uid) continue;
			Yt.splice(n, 1), n--, t.flags & 4 && (t.flags &= -2), t(), t.flags & 4 || (t.flags &= -2);
		}
	}
}
function ln(e) {
	if (Zt.length) {
		let e = [...new Set(Zt)].sort((e, t) => un(e) - un(t));
		if (Zt.length = 0, Qt) {
			for (let t = 0; t < e.length; t++) Qt.push(e[t]);
			return;
		}
		for (Qt = e, $t = 0; $t < Qt.length; $t++) {
			let e = Qt[$t];
			e.flags & 4 && (e.flags &= -2), e.flags & 8 || e(), e.flags &= -2;
		}
		Qt = null, $t = 0;
	}
}
var un = (e) => e.id == null ? e.flags & 2 ? -1 : Infinity : e.id;
function dn(e) {
	try {
		for (Xt = 0; Xt < Yt.length; Xt++) {
			let e = Yt[Xt];
			e && !(e.flags & 8) && (e.flags & 4 && (e.flags &= -2), Gt(e, e.i, e.i ? 15 : 14), e.flags & 4 || (e.flags &= -2));
		}
	} finally {
		for (; Xt < Yt.length; Xt++) {
			let e = Yt[Xt];
			e && (e.flags &= -2);
		}
		Xt = -1, Yt.length = 0, ln(e), tn = null, (Yt.length || Zt.length) && dn(e);
	}
}
var fn = null, pn = null;
function mn(e) {
	let t = fn;
	return fn = e, pn = e && e.type.__scopeId || null, t;
}
function hn(e, t = fn, n) {
	if (!t || e._n) return e;
	let r = (...n) => {
		r._d && Rr(-1);
		let i = mn(t), a = Pr.length, o;
		try {
			o = e(...n);
		} finally {
			for (let e = Pr.length; e > a; e--) Ir();
			mn(i), r._d && Rr(1);
		}
		return o;
	};
	return r._n = !0, r._c = !0, r._d = !0, r;
}
function K(e, n) {
	if (fn === null) return e;
	let r = _i(fn), i = e.dirs ||= [];
	for (let e = 0; e < n.length; e++) {
		let [a, o, s, c = t] = n[e];
		a && (h(a) && (a = {
			mounted: a,
			updated: a
		}), a.deep && Wt(o), i.push({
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
function gn(e, t, n, r) {
	let i = e.dirs, a = t && t.dirs;
	for (let o = 0; o < i.length; o++) {
		let s = i[o];
		a && (s.oldValue = a[o].value);
		let c = s.dir[r];
		c && (Ne(), Kt(c, n, 8, [
			e.el,
			s,
			e,
			t
		]), Pe());
	}
}
var _n = /* @__PURE__ */ Symbol("_vte"), vn = (e) => e.__isTeleport, yn = /* @__PURE__ */ Symbol("_leaveCb");
function bn(e) {
	let t = e[0];
	if (e.length > 1) {
		for (let n of e) if (n.type !== Mr) {
			t = n;
			break;
		}
	}
	return t;
}
function xn(e) {
	if (!An(e)) return vn(e.type) && e.children ? bn(e.children) : e;
	if (e.component) return e.component.subTree;
	let { shapeFlag: t, children: n } = e;
	if (n) {
		if (t & 16) return n[0];
		if (t & 32 && h(n.default)) return n.default();
	}
}
function Sn(e, t) {
	if (e.shapeFlag & 6 && e.component) {
		e.transition = t;
		let n = e.component.subTree;
		Sn(vn(n.type) && xn(n) || n, t);
	} else e.shapeFlag & 128 ? (e.ssContent.transition = t.clone(e.ssContent), e.ssFallback.transition = t.clone(e.ssFallback)) : e.transition = t;
}
// @__NO_SIDE_EFFECTS__
function Cn(e, t) {
	return h(e) ? /* @__PURE__ */ s({ name: e.name }, t, { setup: e }) : e;
}
function wn(e) {
	e.ids = [
		e.ids[0] + e.ids[2]++ + "-",
		0,
		0
	];
}
function Tn(e, t) {
	let n;
	return !!((n = Object.getOwnPropertyDescriptor(e, t)) && !n.configurable);
}
var En = /* @__PURE__ */ new WeakMap();
function Dn(e, n, r, a, o = !1) {
	if (d(e)) {
		e.forEach((e, t) => Dn(e, n && (d(n) ? n[t] : n), r, a, o));
		return;
	}
	if (kn(a) && !o) {
		a.shapeFlag & 512 && a.type.__asyncResolved && a.component.subTree.component && Dn(e, n, r, a.component.subTree);
		return;
	}
	let s = a.shapeFlag & 4 ? _i(a.component) : a.el, l = o ? null : s, { i: f, r: p } = e, m = n && n.r, _ = f.refs === t ? f.refs = {} : f.refs, v = f.setupState, y = /* @__PURE__ */ W(v), b = v === t ? i : (e) => !Tn(_, e) && u(y, e), x = (e, t) => !(t && Tn(_, t));
	if (m != null && m !== p) {
		if (On(n), g(m)) _[m] = null, b(m) && (v[m] = null);
		else if (/* @__PURE__ */ It(m)) {
			let e = n;
			x(m, e.k) && (m.value = null), e.k && (_[e.k] = null);
		}
	}
	if (h(p)) Gt(p, f, 12, [l, _]);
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
					i(), En.delete(e);
				};
				t.id = -1, En.set(e, t), vr(t, r);
			} else On(e), i();
		}
	}
}
function On(e) {
	let t = En.get(e);
	t && (t.flags |= 8, En.delete(e));
}
ie().requestIdleCallback, ie().cancelIdleCallback;
var kn = (e) => !!e.type.__asyncLoader, An = (e) => e.type.__isKeepAlive;
function jn(e, t, n = ii, r = !1) {
	if (n) {
		let i = n[e] || (n[e] = []), a = t.__weh ||= (...r) => {
			Ne();
			let i = si(n), a = Kt(t, n, e, r);
			return i(), Pe(), a;
		};
		return r ? i.unshift(a) : i.push(a), a;
	}
}
var Mn = (e) => (t, n = ii) => {
	(!ui || e === "sp") && jn(e, (...e) => t(...e), n);
}, Nn = Mn("m"), Pn = Mn("bum"), Fn = /* @__PURE__ */ Symbol.for("v-ndc");
function q(e, t, n, r) {
	let i, a = n && n[r], o = d(e);
	if (o || g(e)) {
		let n = o && /* @__PURE__ */ kt(e), r = !1, s = !1;
		n && (r = !/* @__PURE__ */ jt(e), s = /* @__PURE__ */ At(e), e = qe(e)), i = Array(e.length);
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
var In = (e) => e ? li(e) ? _i(e) : In(e.parent) : null, Ln = /* @__PURE__ */ s(/* @__PURE__ */ Object.create(null), {
	$: (e) => e,
	$el: (e) => e.vnode.el,
	$data: (e) => e.data,
	$props: (e) => e.props,
	$attrs: (e) => e.attrs,
	$slots: (e) => e.slots,
	$refs: (e) => e.refs,
	$parent: (e) => In(e.parent),
	$root: (e) => In(e.root),
	$host: (e) => e.ce,
	$emit: (e) => e.emit,
	$options: (e) => e.type,
	$forceUpdate: (e) => e.f ||= () => {
		an(e.update);
	},
	$nextTick: (e) => e.n ||= nn.bind(e.proxy),
	$watch: (e) => r
}), Rn = (e, n) => e !== t && !e.__isScriptSetup && u(e, n), zn = {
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
			else if (Rn(i, n)) return s[n] = 1, i[n];
			else if (u(o, n)) return s[n] = 3, o[n];
			else if (r !== t && u(r, n)) return s[n] = 4, r[n];
			else s[n] = 0;
		}
		let d = Ln[n], f, p;
		if (d) return n === "$attrs" && We(e.attrs, "get", ""), d(e);
		if ((f = c.__cssModules) && (f = f[n])) return f;
		if (r !== t && u(r, n)) return s[n] = 4, r[n];
		if (p = l.config.globalProperties, u(p, n)) return p[n];
	},
	set({ _: e }, t, n) {
		let { data: r, setupState: i, ctx: a } = e;
		return Rn(i, t) ? (i[t] = n, !0) : u(e.props, t) || t[0] === "$" && t.slice(1) in e ? !1 : (a[t] = n, !0);
	},
	has({ _: { data: e, setupState: t, accessCache: n, ctx: r, appContext: i, props: a, type: o } }, s) {
		let c;
		return !!(n[s] || Rn(t, s) || u(a, s) || u(r, s) || u(Ln, s) || u(i.config.globalProperties, s) || (c = o.__cssModules) && c[s]);
	},
	defineProperty(e, t, n) {
		return n.get == null ? u(n, "value") && this.set(e, t, n.value, null) : e._.accessCache[t] = 0, Reflect.defineProperty(e, t, n);
	}
};
function Bn() {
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
var Vn = 0;
function Hn(e, t) {
	return function(n, r = null) {
		h(n) || (n = s({}, n)), r != null && !v(r) && (r = null);
		let i = Bn(), a = /* @__PURE__ */ new WeakSet(), o = [], c = !1, l = i.app = {
			_uid: Vn++,
			_component: n,
			_props: r,
			_container: null,
			_context: i,
			_instance: null,
			version: bi,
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
					let u = l._ceVNode || Gr(n, r);
					return u.appContext = i, s === !0 ? s = "svg" : s === !1 && (s = void 0), o && t ? t(u, a) : e(u, a, s), c = !0, l._container = a, a.__vue_app__ = l, _i(u.component);
				}
			},
			onUnmount(e) {
				o.push(e);
			},
			unmount() {
				c && (Kt(o, l._instance, 16), e(null, l._container), delete l._container.__vue_app__);
			},
			provide(e, t) {
				return i.provides[e] = t, l;
			},
			runWithContext(e) {
				let t = Un;
				Un = l;
				try {
					return e();
				} finally {
					Un = t;
				}
			}
		};
		return l;
	};
}
var Un = null, Wn = (e, t) => t === "modelValue" || t === "model-value" ? e.modelModifiers : e[`${t}Modifiers`] || e[`${E(t)}Modifiers`] || e[`${D(t)}Modifiers`];
function Gn(e, n, ...r) {
	if (e.isUnmounted) return;
	let i = e.vnode.props || t, a = r, o = n.startsWith("update:"), s = o && Wn(i, n.slice(7));
	s && (s.trim && (a = r.map((e) => g(e) ? e.trim() : e)), s.number && (a = a.map(re)));
	let c, l = i[c = k(n)] || i[c = k(E(n))];
	!l && o && (l = i[c = k(D(n))]), l && Kt(l, e, 6, a);
	let u = i[c + "Once"];
	if (u) {
		if (!e.emitted) e.emitted = {};
		else if (e.emitted[c]) return;
		e.emitted[c] = !0, Kt(u, e, 6, a);
	}
}
function Kn(e, t, n = !1) {
	let r = t.emitsCache, i = r.get(e);
	if (i !== void 0) return i;
	let a = e.emits, o = {};
	return a ? (d(a) ? a.forEach((e) => o[e] = null) : s(o, a), v(e) && r.set(e, o), o) : (v(e) && r.set(e, null), null);
}
function qn(e, t) {
	return !e || !a(t) ? !1 : (t = t.slice(2), t = t === "Once" ? t : t.replace(/Once$/, ""), u(e, t[0].toLowerCase() + t.slice(1)) || u(e, D(t)) || u(e, t));
}
function Jn(e) {
	let { type: t, vnode: n, proxy: r, withProxy: i, propsOptions: [a], slots: s, attrs: c, emit: l, render: u, renderCache: d, props: f, data: p, setupState: m, ctx: h, inheritAttrs: g } = e, _ = mn(e), v, y;
	try {
		if (n.shapeFlag & 4) {
			let e = i || r, t = e;
			v = Xr(u.call(t, e, d, f, m, p, h)), y = c;
		} else {
			let e = t;
			v = Xr(e.length > 1 ? e(f, {
				attrs: c,
				slots: s,
				emit: l
			}) : e(f, null)), y = t.props ? c : Yn(c);
		}
	} catch (t) {
		Pr.length = 0, qt(t, e, 1), v = Gr(Mr);
	}
	let b = v;
	if (y && g !== !1) {
		let e = Object.keys(y), { shapeFlag: t } = b;
		e.length && t & 7 && (a && e.some(o) && (y = Xn(y, a)), b = Jr(b, y, !1, !0));
	}
	return n.dirs && (b = Jr(b, null, !1, !0), b.dirs = b.dirs ? b.dirs.concat(n.dirs) : n.dirs), n.transition && Sn(vn(b.type) && xn(b) || b, n.transition), v = b, mn(_), v;
}
var Yn = (e) => {
	let t;
	for (let n in e) (n === "class" || n === "style" || a(n)) && ((t ||= {})[n] = e[n]);
	return t;
}, Xn = (e, t) => {
	let n = {};
	for (let r in e) (!o(r) || !(r.slice(9) in t)) && (n[r] = e[r]);
	return n;
};
function Zn(e, t, n) {
	let { props: r, children: i, component: a } = e, { props: o, children: s, patchFlag: c } = t, l = a.emitsOptions;
	if (t.dirs || t.transition) return !0;
	if (n && c >= 0) {
		if (c & 1024) return !0;
		if (c & 16) return r ? Qn(r, o, l) : !!o;
		if (c & 8) {
			let e = t.dynamicProps;
			for (let t = 0; t < e.length; t++) {
				let n = e[t];
				if ($n(o, r, n) && !qn(l, n)) return !0;
			}
		}
	} else return (i || s) && (!s || !s.$stable) ? !0 : r === o ? !1 : r ? !o || Qn(r, o, l) : !!o;
	return !1;
}
function Qn(e, t, n) {
	let r = Object.keys(t);
	if (r.length !== Object.keys(e).length) return !0;
	for (let i = 0; i < r.length; i++) {
		let a = r[i];
		if ($n(t, e, a) && !qn(n, a)) return !0;
	}
	return !1;
}
function $n(e, t, n) {
	let r = e[n], i = t[n];
	return n === "style" && v(r) && v(i) ? !he(r, i) : r !== i;
}
function er({ vnode: e, parent: t, suspense: n }, r) {
	for (; t;) {
		let n = t.subTree;
		if (n.suspense && n.suspense.activeBranch === e && (n.suspense.vnode.el = n.el = r, e = n), n === e) (e = t.vnode).el = r, t = t.parent;
		else break;
	}
	n && n.activeBranch === e && (n.vnode.el = r);
}
var tr = {}, nr = () => Object.create(tr), rr = (e) => Object.getPrototypeOf(e) === tr;
function ir(e, t, n, r = !1) {
	let i = {}, a = nr();
	e.propsDefaults = /* @__PURE__ */ Object.create(null), or(e, t, i, a);
	for (let t in e.propsOptions[0]) t in i || (i[t] = void 0);
	e.props = n ? r ? i : /* @__PURE__ */ Et(i) : e.type.props ? i : a, e.attrs = a;
}
function ar(e, t, n, r) {
	let { props: i, attrs: a, vnode: { patchFlag: o } } = e, s = /* @__PURE__ */ W(i), [c] = e.propsOptions, l = !1;
	if ((r || o > 0) && !(o & 16)) {
		if (o & 8) {
			let n = e.vnode.dynamicProps;
			for (let r = 0; r < n.length; r++) {
				let o = n[r];
				if (qn(e.emitsOptions, o)) continue;
				let d = t[o];
				if (c) {
					if (u(a, o)) d !== a[o] && (a[o] = d, l = !0);
					else {
						let t = E(o);
						i[t] = sr(c, s, t, d, e, !1);
					}
				} else d !== a[o] && (a[o] = d, l = !0);
			}
		}
	} else {
		or(e, t, i, a) && (l = !0);
		let r;
		for (let a in s) (!t || !u(t, a) && ((r = D(a)) === a || !u(t, r))) && (c ? n && (n[a] !== void 0 || n[r] !== void 0) && (i[a] = sr(c, s, a, void 0, e, !0)) : delete i[a]);
		if (a !== s) for (let e in a) (!t || !u(t, e)) && (delete a[e], l = !0);
	}
	l && Ge(e.attrs, "set", "");
}
function or(e, n, r, i) {
	let [a, o] = e.propsOptions, s = !1, c;
	if (n) for (let t in n) {
		if (ee(t)) continue;
		let l = n[t], d;
		a && u(a, d = E(t)) ? !o || !o.includes(d) ? r[d] = l : (c ||= {})[d] = l : qn(e.emitsOptions, t) || (!(t in i) || l !== i[t]) && (i[t] = l, s = !0);
	}
	if (o) {
		let n = /* @__PURE__ */ W(r), i = c || t;
		for (let t = 0; t < o.length; t++) {
			let s = o[t];
			r[s] = sr(a, n, s, i[s], e, !u(i, s));
		}
	}
	return s;
}
function sr(e, t, n, r, i, a) {
	let o = e[n];
	if (o != null) {
		let e = u(o, "default");
		if (e && r === void 0) {
			let e = o.default;
			if (o.type !== Function && !o.skipFactory && h(e)) {
				let { propsDefaults: a } = i;
				if (n in a) r = a[n];
				else {
					let o = si(i);
					r = a[n] = e.call(null, t), o();
				}
			} else r = e;
			i.ce && i.ce._setProp(n, r);
		}
		o[0] && (a && !e ? r = !1 : o[1] && (r === "" || r === D(n)) && (r = !0));
	}
	return r;
}
function cr(e, r, i = !1) {
	let a = r.propsCache, o = a.get(e);
	if (o) return o;
	let c = e.props, l = {}, f = [];
	if (!c) return v(e) && a.set(e, n), n;
	if (d(c)) for (let e = 0; e < c.length; e++) {
		let n = E(c[e]);
		lr(n) && (l[n] = t);
	}
	else if (c) for (let e in c) {
		let t = E(e);
		if (lr(t)) {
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
function lr(e) {
	return e[0] !== "$" && !ee(e);
}
var ur = (e) => e === "_" || e === "_ctx" || e === "$stable", dr = (e) => d(e) ? e.map(Xr) : [Xr(e)], fr = (e, t, n) => {
	if (t._n) return t;
	let r = hn((...e) => dr(t(...e)), n);
	return r._c = !1, r;
}, pr = (e, t, n) => {
	let r = e._ctx;
	for (let n in e) {
		if (ur(n)) continue;
		let i = e[n];
		if (h(i)) t[n] = fr(n, i, r);
		else if (i != null) {
			let e = dr(i);
			t[n] = () => e;
		}
	}
}, mr = (e, t) => {
	let n = dr(t);
	e.slots.default = () => n;
}, hr = (e, t, n) => {
	for (let r in t) (n || !ur(r)) && (e[r] = t[r]);
}, gr = (e, t, n) => {
	let r = e.slots = nr();
	if (e.vnode.shapeFlag & 32) {
		let e = t._;
		e ? (hr(r, t, n), n && M(r, "_", e, !0)) : pr(t, r);
	} else t && mr(e, t);
}, _r = (e, n, r) => {
	let { vnode: i, slots: a } = e, o = !0, s = t;
	if (i.shapeFlag & 32) {
		let e = n._;
		e ? r && e === 1 ? o = !1 : hr(a, n, r) : (o = !n.$stable, pr(n, a)), s = n;
	} else n && (mr(e, n), s = { default: 1 });
	if (o) for (let e in a) !ur(e) && s[e] == null && delete a[e];
}, vr = Ar;
function yr(e) {
	return br(e);
}
function br(e, i) {
	let a = ie();
	a.__VUE__ = !0;
	let { insert: o, remove: s, patchProp: c, createElement: l, createText: u, createComment: d, setText: f, setElementText: p, parentNode: m, nextSibling: h, setScopeId: g = r, insertStaticContent: _ } = e, v = (e, t, r, i = null, a = null, o = null, s = void 0, c = null, l = !!t.dynamicChildren) => {
		if (e === t) return;
		e && !Hr(e, t) && (i = fe(e), ce(e, a, o, !0), e = null), t.patchFlag === -2 && (l = !1, t.dynamicChildren = null), t.dynamicChildren && e && e.dynamicChildren && e.dynamicChildren.hasOnce && (t.dynamicChildren === n && (t.dynamicChildren = []), t.dynamicChildren.hasOnce = !0);
		let { type: u, ref: d, shapeFlag: f } = t;
		switch (u) {
			case jr:
				y(e, t, r, i);
				break;
			case Mr:
				b(e, t, r, i);
				break;
			case Nr:
				e ?? x(t, r, i, s);
				break;
			case J:
				k(e, t, r, i, a, o, s, c, l);
				break;
			default: f & 1 ? w(e, t, r, i, a, o, s, c, l) : f & 6 ? A(e, t, r, i, a, o, s, c, l) : (f & 64 || f & 128) && u.process(e, t, r, i, a, o, s, c, l, he);
		}
		d != null && a ? Dn(d, e && e.ref, o, t || e, !t) : d == null && e && e.ref != null && Dn(e.ref, null, o, e, !0);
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
		if (d = e.el = l(e.type, a, m && m.is, m), h & 8 ? p(d, e.children) : h & 16 && E(e.children, d, null, r, i, xr(e, a), s, u), _ && gn(e, null, r, "created"), te(d, e, e.scopeId, s, r), m) {
			for (let e in m) e !== "value" && !ee(e) && c(d, e, null, m[e], a, r);
			"value" in m && c(d, "value", null, m.value, a), (f = m.onVnodeBeforeMount) && ei(f, r, e);
		}
		_ && gn(e, null, r, "beforeMount");
		let v = Cr(i, g);
		v && g.beforeEnter(d), o(d, t, n), ((f = m && m.onVnodeMounted) || v || _) && vr(() => {
			try {
				f && ei(f, r, e), v && g.enter(d), _ && gn(e, null, r, "mounted");
			} finally {}
		}, i);
	}, te = (e, t, n, r, i) => {
		if (n && g(e, n), r) for (let t = 0; t < r.length; t++) g(e, r[t]);
		if (i) {
			let n = i.subTree;
			if (t === n || kr(n.type) && (n.ssContent === t || n.ssFallback === t)) {
				let t = i.vnode;
				te(e, t, t.scopeId, t.slotScopeIds, i.parent);
			}
		}
	}, E = (e, t, n, r, i, a, o, s, c = 0) => {
		for (let l = c; l < e.length; l++) {
			let c = e[l] = s ? Zr(e[l]) : Xr(e[l]);
			v(null, c, t, n, r, i, a, o, s);
		}
	}, ne = (e, n, r, i, a, o, s) => {
		let l = n.el = e.el, { patchFlag: u, dynamicChildren: d, dirs: f } = n;
		u |= e.patchFlag & 16;
		let m = e.props || t, h = n.props || t, g;
		if (r && Sr(r, !1), (g = h.onVnodeBeforeUpdate) && ei(g, r, n, e), f && gn(n, e, r, "beforeUpdate"), r && Sr(r, !0), d && (!e.dynamicChildren || e.dynamicChildren.length !== d.length) && (u = 0, s = !1, d = null), (m.innerHTML && h.innerHTML == null || m.textContent && h.textContent == null) && p(l, ""), d ? D(e.dynamicChildren, d, l, r, i, xr(n, a), o) : s || ae(e, n, l, null, r, i, xr(n, a), o, !1), u > 0) {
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
		((g = h.onVnodeUpdated) || f) && vr(() => {
			g && ei(g, r, n, e), f && gn(n, e, r, "updated");
		}, i);
	}, D = (e, t, n, r, i, a, o) => {
		for (let s = 0; s < t.length; s++) {
			let c = e[s], l = t[s], u = c.el && (c.type === J || !Hr(c, l) || c.shapeFlag & 198) ? m(c.el) : n;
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
		h && (c = c ? c.concat(h) : h), e == null ? (o(d, n, r), o(f, n, r), E(t.children || [], n, f, i, a, s, c, l)) : p > 0 && p & 64 && m && e.dynamicChildren && e.dynamicChildren.length === m.length ? (D(e.dynamicChildren, m, n, i, a, s, c), (t.key != null || i && t === i.subTree) && wr(e, t, !0)) : ae(e, t, n, f, i, a, s, c, l);
	}, A = (e, t, n, r, i, a, o, s, c) => {
		t.slotScopeIds = s, e == null ? t.shapeFlag & 512 ? i.ctx.activate(t, n, r, o, c) : M(t, n, r, i, a, o, c) : re(e, t, c);
	}, M = (e, t, n, r, i, a, o) => {
		let s = e.component = ri(e, r, i);
		if (An(e) && (s.ctx.renderer = he), di(s, !1, o), s.asyncDep) {
			if (i && i.registerDep(s, N, o), !e.el) {
				let r = s.subTree = Gr(Mr);
				b(null, r, t, n), e.placeholder = r.el;
			}
		} else N(s, e, t, n, i, a, o);
	}, re = (e, t, n) => {
		let r = t.component = e.component;
		if (Zn(e, t, n)) {
			if (r.asyncDep && !r.asyncResolved) {
				t.el = e.el, P(r, t, n);
				return;
			}
			r.next = t, r.update();
		} else t.el = e.el, r.vnode = t;
	}, N = (e, t, n, r, i, a, o) => {
		let s = () => {
			if (e.isMounted) {
				let { next: t, bu: n, u: r, parent: s, vnode: c } = e;
				{
					let n = Er(e);
					if (n) {
						t && (t.el = c.el, P(e, t, o)), n.asyncDep.then(() => {
							vr(() => {
								e.isUnmounted || l();
							}, i);
						});
						return;
					}
				}
				let u = t, d;
				Sr(e, !1), t ? (t.el = c.el, P(e, t, o)) : t = c, n && j(n), (d = t.props && t.props.onVnodeBeforeUpdate) && ei(d, s, t, c), Sr(e, !0);
				let f = Jn(e), p = e.subTree;
				e.subTree = f, v(p, f, m(p.el), fe(p), e, i, a), t.el = f.el, u === null && er(e, f.el), r && vr(r, i), (d = t.props && t.props.onVnodeUpdated) && vr(() => ei(d, s, t, c), i);
			} else {
				let o, { el: s, props: c } = t, { bm: l, m: u, parent: d, root: f, type: p } = e, m = kn(t);
				if (Sr(e, !1), l && j(l), !m && (o = c && c.onVnodeBeforeMount) && ei(o, d, t), Sr(e, !0), s && L) {
					let t = () => {
						e.subTree = Jn(e), L(s, e.subTree, e, i, null);
					};
					m && p.__asyncHydrate ? p.__asyncHydrate(s, e, t) : t();
				} else {
					f.ce && f.ce._hasShadowRoot() && f.ce._injectChildStyle(p, e.parent ? e.parent.type : void 0);
					let o = e.subTree = Jn(e);
					v(null, o, n, r, e, i, a), t.el = o.el;
				}
				if (u && vr(u, i), !m && (o = c && c.onVnodeMounted)) {
					let e = t;
					vr(() => ei(o, d, e), i);
				}
				(t.shapeFlag & 256 || d && kn(d.vnode) && d.vnode.shapeFlag & 256) && e.a && vr(e.a, i), e.isMounted = !0, t = n = r = null;
			}
		};
		e.scope.on();
		let c = e.effect = new be(s);
		e.scope.off();
		let l = e.update = c.run.bind(c), u = e.job = c.runIfDirty.bind(c);
		u.i = e, u.id = e.uid, c.scheduler = () => an(u), Sr(e, !0), l();
	}, P = (e, t, n) => {
		t.component = e;
		let r = e.vnode.props;
		e.vnode = t, e.next = null, ar(e, t.props, r, n), _r(e, t.children, n), Ne(), cn(e), Pe();
	}, ae = (e, t, n, r, i, a, o, s, c = !1) => {
		let l = e && e.children, u = e ? e.shapeFlag : 0, d = t.children, { patchFlag: f, shapeFlag: m } = t;
		if (f > 0) {
			if (f & 128) {
				F(l, d, n, r, i, a, o, s, c);
				return;
			}
			if (f & 256) {
				oe(l, d, n, r, i, a, o, s, c);
				return;
			}
		}
		m & 8 ? (u & 16 && de(l, i, a), d !== l && p(n, d)) : u & 16 ? m & 16 ? F(l, d, n, r, i, a, o, s, c) : de(l, i, a, !0) : (u & 8 && p(n, ""), m & 16 && E(d, n, r, i, a, o, s, c));
	}, oe = (e, t, r, i, a, o, s, c, l) => {
		e ||= n, t ||= n;
		let u = e.length, d = t.length, f = Math.min(u, d), p = 0;
		for (; p < f; p++) {
			let n = t[p] = l ? Zr(t[p]) : Xr(t[p]);
			v(e[p], n, r, null, a, o, s, c, l);
		}
		u > d ? de(e, a, o, !0, !1, f) : E(t, r, i, a, o, s, c, l, f);
	}, F = (e, t, r, i, a, o, s, c, l) => {
		let u = 0, d = t.length, f = e.length - 1, p = d - 1;
		for (; u <= f && u <= p;) {
			let n = e[u], i = t[u] = l ? Zr(t[u]) : Xr(t[u]);
			if (Hr(n, i)) v(n, i, r, null, a, o, s, c, l);
			else break;
			u++;
		}
		for (; u <= f && u <= p;) {
			let n = e[f], i = t[p] = l ? Zr(t[p]) : Xr(t[p]);
			if (Hr(n, i)) v(n, i, r, null, a, o, s, c, l);
			else break;
			f--, p--;
		}
		if (u > f) {
			if (u <= p) {
				let e = p + 1, n = e < d ? t[e].el : i;
				for (; u <= p;) v(null, t[u] = l ? Zr(t[u]) : Xr(t[u]), r, n, a, o, s, c, l), u++;
			}
		} else if (u > p) for (; u <= f;) ce(e[u], a, o, !0), u++;
		else {
			let m = u, h = u, g = /* @__PURE__ */ new Map();
			for (u = h; u <= p; u++) {
				let e = t[u] = l ? Zr(t[u]) : Xr(t[u]);
				e.key != null && g.set(e.key, u);
			}
			let _, y = 0, b = p - h + 1, x = !1, S = 0, C = Array(b);
			for (u = 0; u < b; u++) C[u] = 0;
			for (u = m; u <= f; u++) {
				let n = e[u];
				if (y >= b) {
					ce(n, a, o, !0);
					continue;
				}
				let i;
				if (n.key != null) i = g.get(n.key);
				else for (_ = h; _ <= p; _++) if (C[_ - h] === 0 && Hr(n, t[_])) {
					i = _;
					break;
				}
				i === void 0 ? ce(n, a, o, !0) : (C[i - h] = u + 1, i >= S ? S = i : x = !0, v(n, t[i], r, null, a, o, s, c, l), y++);
			}
			let w = x ? Tr(C) : n;
			for (_ = w.length - 1, u = b - 1; u >= 0; u--) {
				let e = h + u, n = t[e], f = t[e + 1], p = e + 1 < d ? f.el || Or(f) : i;
				C[u] === 0 ? v(null, n, r, p, a, o, s, c, l) : x && (_ < 0 || u !== w[_] ? se(n, r, p, 2) : _--);
			}
		}
	}, se = (e, t, n, r, i = null) => {
		let { el: a, type: c, transition: l, children: u, shapeFlag: d } = e;
		if (d & 6) {
			se(e.component.subTree, t, n, r);
			return;
		}
		if (d & 128) {
			e.suspense.move(t, n, r);
			return;
		}
		if (d & 64) {
			c.move(e, t, n, he);
			return;
		}
		if (c === J) {
			o(a, t, n);
			for (let e = 0; e < u.length; e++) se(u[e], t, n, r);
			o(e.anchor, t, n);
			return;
		}
		if (c === Nr) {
			S(e, t, n);
			return;
		}
		if (r !== 2 && d & 1 && l) {
			if (r === 0) l.persisted && !a[yn] ? o(a, t, n) : (l.beforeEnter(a), o(a, t, n), vr(() => l.enter(a), i));
			else {
				let { leave: r, delayLeave: i, afterLeave: c } = l, u = () => {
					e.ctx.isUnmounted ? s(a) : o(a, t, n);
				}, d = () => {
					let e = a._isLeaving || !!a[yn];
					a._isLeaving && a[yn](!0), l.persisted && !e ? u() : r(a, () => {
						u(), c && c();
					});
				};
				i ? i(a, u, d) : d();
			}
		} else o(a, t, n);
	}, ce = (e, t, n, r = !1, i = !1) => {
		let { type: a, props: o, ref: s, children: c, dynamicChildren: l, shapeFlag: u, patchFlag: d, dirs: f, cacheIndex: p, memo: m } = e;
		if ((d === -2 || l && l.hasOnce) && (i = !1), s != null && (Ne(), Dn(s, null, n, e, !0), Pe()), p != null && (!e.ctx || e.ctx === t) && (t.renderCache[p] = void 0), u & 256) {
			t.ctx.deactivate(e);
			return;
		}
		let h = u & 1 && f, g = !kn(e), _;
		if (g && (_ = o && o.onVnodeBeforeUnmount) && ei(_, t, e), u & 6) ue(e.component, n, r);
		else {
			if (u & 128) {
				e.suspense.unmount(n, r);
				return;
			}
			h && gn(e, null, t, "beforeUnmount"), u & 64 ? e.type.remove(e, t, n, he, r) : l && !l.hasOnce && (a !== J || d > 0 && d & 64) ? de(l, t, n, !1, !0) : (a === J && d & 384 || !i && u & 16) && de(c, t, n), r && le(e);
		}
		let v = m != null && p == null;
		(g && (_ = o && o.onVnodeUnmounted) || h || v) && vr(() => {
			_ && ei(_, t, e), h && gn(e, null, t, "unmounted"), v && (e.el = null);
		}, n);
	}, le = (e) => {
		let { type: t, el: n, anchor: r, transition: i } = e;
		if (t === J) {
			I(n, r);
			return;
		}
		if (t === Nr) {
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
	}, I = (e, t) => {
		let n;
		for (; e !== t;) n = h(e), s(e), e = n;
		s(t);
	}, ue = (e, t, n) => {
		let { bum: r, scope: i, job: a, subTree: o, um: s, m: c, a: l } = e;
		Dr(c), Dr(l), r && j(r), i.stop(), a ? (a.flags |= 8, ce(o, e, t, n)) : e.vnode.el && o && (o.transition = e.vnode.transition, ce(o, e, t, n)), s && vr(s, t), vr(() => {
			e.isUnmounted = !0;
		}, t);
	}, de = (e, t, n, r = !1, i = !1, a = 0) => {
		for (let o = a; o < e.length; o++) ce(e[o], t, n, r, i);
	}, fe = (e) => {
		if (e.shapeFlag & 6) return fe(e.component.subTree);
		if (e.shapeFlag & 128) return e.suspense.next();
		let t = h(e.anchor || e.el), n = t && t[_n];
		return n ? h(n) : t;
	}, pe = !1, me = (e, t, n) => {
		let r;
		e == null ? t._vnode && (ce(t._vnode, null, null, !0), r = t._vnode.component) : v(t._vnode || null, e, t, null, null, null, n), t._vnode = e, pe ||= (pe = !0, cn(r), ln(), !1);
	}, he = {
		p: v,
		um: ce,
		m: se,
		r: le,
		mt: M,
		mc: E,
		pc: ae,
		pbc: D,
		n: fe,
		o: e
	}, ge, L;
	return i && ([ge, L] = i(he)), {
		render: me,
		hydrate: ge,
		createApp: Hn(me, ge)
	};
}
function xr({ type: e, props: t }, n) {
	return n === "svg" && e === "foreignObject" || n === "mathml" && e === "annotation-xml" && t && t.encoding && t.encoding.includes("html") ? void 0 : n;
}
function Sr({ effect: e, job: t }, n) {
	n ? (e.flags |= 32, t.flags |= 4) : (e.flags &= -33, t.flags &= -5);
}
function Cr(e, t) {
	return (!e || e && !e.pendingBranch) && t && !t.persisted;
}
function wr(e, t, n = !1) {
	let r = e.children, i = t.children;
	if (d(r) && d(i)) for (let e = 0; e < r.length; e++) {
		let t = r[e], a = i[e];
		a.shapeFlag & 1 && !a.dynamicChildren && ((a.patchFlag <= 0 || a.patchFlag === 32) && (a = i[e] = Zr(i[e]), a.el = t.el), !n && a.patchFlag !== -2 && wr(t, a)), a.type === jr && (a.patchFlag === -1 && (a = i[e] = Zr(a)), a.el = t.el), a.type === Mr && !a.el && (a.el = t.el);
	}
}
function Tr(e) {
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
function Er(e) {
	let t = e.subTree.component;
	if (t) return t.asyncDep && !t.asyncResolved ? t : Er(t);
}
function Dr(e) {
	if (e) for (let t = 0; t < e.length; t++) e[t].flags |= 8;
}
function Or(e) {
	if (e.placeholder) return e.placeholder;
	let t = e.component;
	return t ? Or(t.subTree) : null;
}
var kr = (e) => e.__isSuspense;
function Ar(e, t) {
	t && t.pendingBranch ? d(e) ? t.effects.push(...e) : t.effects.push(e) : sn(e);
}
var J = /* @__PURE__ */ Symbol.for("v-fgt"), jr = /* @__PURE__ */ Symbol.for("v-txt"), Mr = /* @__PURE__ */ Symbol.for("v-cmt"), Nr = /* @__PURE__ */ Symbol.for("v-stc"), Pr = [], Fr = null;
function Y(e = !1) {
	Pr.push(Fr = e ? null : []);
}
function Ir() {
	Pr.pop(), Fr = Pr[Pr.length - 1] || null;
}
var Lr = 1;
function Rr(e, t = !1) {
	Lr += e, e < 0 && Fr && t && (Fr.hasOnce = !0);
}
function zr(e) {
	return e.dynamicChildren = Lr > 0 ? Fr || n : null, Ir(), Lr > 0 && Fr && Fr.push(e), e;
}
function X(e, t, n, r, i, a) {
	return zr(Z(e, t, n, r, i, a, !0));
}
function Br(e, t, n, r, i) {
	return zr(Gr(e, t, n, r, i, !0));
}
function Vr(e) {
	return e ? e.__v_isVNode === !0 : !1;
}
function Hr(e, t) {
	return e.type === t.type && e.key === t.key;
}
var Ur = ({ key: e }) => e ?? null, Wr = ({ ref: e, ref_key: t, ref_for: n }) => (typeof e == "number" && (e = "" + e), e == null ? null : g(e) || /* @__PURE__ */ It(e) || h(e) ? {
	i: fn,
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
		key: t && Ur(t),
		ref: t && Wr(t),
		scopeId: pn,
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
		ctx: fn
	};
	return s ? (Qr(c, n), a & 128 && e.normalize(c)) : n && (c.shapeFlag |= g(n) ? 8 : 16), Lr > 0 && !o && Fr && (c.patchFlag > 0 || a & 6) && c.patchFlag !== 32 && Fr.push(c), c;
}
var Gr = Kr;
function Kr(e, t = null, n = null, r = 0, i = null, a = !1) {
	if ((!e || e === Fn) && (e = Mr), Vr(e)) {
		let r = Jr(e, t, !0);
		return n && Qr(r, n), Lr > 0 && !a && Fr && (r.shapeFlag & 6 ? Fr[Fr.indexOf(e)] = r : Fr.push(r)), r.patchFlag = -2, r;
	}
	if (vi(e) && (e = e.__vccOpts), t) {
		t = qr(t);
		let { class: e, style: n } = t;
		e && !g(e) && (t.class = ce(e)), v(n) && (/* @__PURE__ */ Mt(n) && !d(n) && (n = s({}, n)), t.style = P(n));
	}
	let o = g(e) ? 1 : kr(e) ? 128 : vn(e) ? 64 : v(e) ? 4 : h(e) ? 2 : 0;
	return Z(e, t, n, r, i, o, a, !0);
}
function qr(e) {
	return e ? /* @__PURE__ */ Mt(e) || rr(e) ? s({}, e) : e : null;
}
function Jr(e, t, n = !1, r = !1) {
	let { props: i, ref: a, patchFlag: o, children: s, transition: c } = e, l = t ? $r(i || {}, t) : i, u = {
		__v_isVNode: !0,
		__v_skip: !0,
		type: e.type,
		props: l,
		key: l && Ur(l),
		ref: t && t.ref ? n && a ? d(a) ? a.concat(Wr(t)) : [a, Wr(t)] : Wr(t) : a,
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
		ssContent: e.ssContent && Jr(e.ssContent),
		ssFallback: e.ssFallback && Jr(e.ssFallback),
		placeholder: e.placeholder,
		el: e.el,
		anchor: e.anchor,
		ctx: e.ctx,
		ce: e.ce,
		cacheIndex: e.cacheIndex
	};
	return c && r && Sn(u, c.clone(u)), u;
}
function Yr(e = " ", t = 0) {
	return Gr(jr, null, e, t);
}
function Q(e = "", t = !1) {
	return t ? (Y(), Br(Mr, null, e)) : Gr(Mr, null, e);
}
function Xr(e) {
	return e == null || typeof e == "boolean" ? Gr(Mr) : d(e) ? Gr(J, null, e.slice()) : Vr(e) ? Zr(e) : Gr(jr, null, String(e));
}
function Zr(e) {
	return e.el === null && e.patchFlag !== -1 || e.memo ? e : Jr(e);
}
function Qr(e, t) {
	let n = 0, { shapeFlag: r } = e;
	if (t == null) t = null;
	else if (d(t)) n = 16;
	else if (typeof t == "object") {
		if (r & 65) {
			let n = t.default;
			n && (n._c && (n._d = !1), Qr(e, n()), n._c && (n._d = !0));
			return;
		}
		{
			n = 32;
			let r = t._;
			!r && !rr(t) ? t._ctx = fn : r === 3 && fn && (fn.slots._ === 1 ? t._ = 1 : (t._ = 2, e.patchFlag |= 1024));
		}
	} else if (h(t)) {
		if (r & 65) {
			Qr(e, { default: t });
			return;
		}
		t = {
			default: t,
			_ctx: fn
		}, n = 32;
	} else t = String(t), r & 64 ? (n = 16, t = [Yr(t)]) : n = 8;
	e.children = t, e.shapeFlag |= n;
}
function $r(...e) {
	let t = {};
	for (let n = 0; n < e.length; n++) {
		let r = e[n];
		for (let e in r) if (e === "class") t.class !== r.class && (t.class = ce([t.class, r.class]));
		else if (e === "style") t.style = P([t.style, r.style]);
		else if (a(e)) {
			let n = t[e], i = r[e];
			i && n !== i && !(d(n) && n.includes(i)) ? t[e] = n ? [].concat(n, i) : i : i == null && n == null && !o(e) && (t[e] = i);
		} else e !== "" && (t[e] = r[e]);
	}
	return t;
}
function ei(e, t, n, r = null) {
	Kt(e, t, 7, [n, r]);
}
var ti = Bn(), ni = 0;
function ri(e, n, r) {
	let i = e.type, a = (n ? n.appContext : e.appContext) || ti, o = {
		uid: ni++,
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
		scope: new ye(!0),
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
		propsOptions: cr(i, a),
		emitsOptions: Kn(i, a),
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
	return o.ctx = { _: o }, o.root = n ? n.root : o, o.emit = Gn.bind(null, o), e.ce && e.ce(o), o;
}
var ii = null, ai, oi;
{
	let e = ie(), t = (t, n) => {
		let r;
		return (r = e[t]) || (r = e[t] = []), r.push(n), (e) => {
			r.length > 1 ? r.forEach((t) => t(e)) : r[0](e);
		};
	};
	ai = t("__VUE_INSTANCE_SETTERS__", (e) => ii = e), oi = t("__VUE_SSR_SETTERS__", (e) => ui = e);
}
var si = (e) => {
	let t = ii;
	return ai(e), e.scope.on(), () => {
		e.scope.off(), ai(t);
	};
}, ci = () => {
	ii && ii.scope.off(), ai(null);
};
function li(e) {
	return e.vnode.shapeFlag & 4;
}
var ui = !1;
function di(e, t = !1, n = !1) {
	t && oi(t);
	let { props: r, children: i } = e.vnode, a = li(e);
	ir(e, r, a, t), gr(e, i, n || t);
	let o = a ? fi(e, t) : void 0;
	return t && oi(!1), o;
}
function fi(e, t) {
	let n = e.type;
	e.accessCache = /* @__PURE__ */ Object.create(null), e.proxy = new Proxy(e.ctx, zn);
	let { setup: r } = n;
	if (r) {
		Ne();
		let n = e.setupContext = r.length > 1 ? gi(e) : null, i = si(e), a = Gt(r, e, 0, [e.props, n]), o = y(a);
		if (Pe(), i(), (o || e.sp) && !kn(e) && wn(e), o) {
			if (a.then(ci, ci), t) return a.then((n) => {
				oi(!0);
				try {
					pi(e, n, t);
				} finally {
					oi(!1);
				}
			}).catch((t) => {
				qt(t, e, 0);
			});
			e.asyncDep = a;
		} else pi(e, a, t);
	} else mi(e, t);
}
function pi(e, t, n) {
	h(t) ? e.type.__ssrInlineRender ? e.ssrRender = t : e.render = t : v(t) && (e.setupState = Vt(t)), mi(e, n);
}
function mi(e, t, n) {
	let i = e.type;
	e.render ||= i.render || r;
}
var hi = { get(e, t) {
	return We(e, "get", ""), e[t];
} };
function gi(e) {
	return {
		attrs: new Proxy(e.attrs, hi),
		slots: e.slots,
		emit: e.emit,
		expose: (t) => {
			e.exposed = t || {};
		}
	};
}
function _i(e) {
	return e.exposed ? e.exposeProxy ||= new Proxy(Vt(Nt(e.exposed)), {
		get(t, n) {
			if (n in t) return t[n];
			if (n in Ln) return Ln[n](e);
		},
		has(e, t) {
			return t in e || t in Ln;
		}
	}) : e.proxy;
}
function vi(e) {
	return h(e) && "__vccOpts" in e;
}
var yi = (e, t) => /* @__PURE__ */ Ut(e, t, ui), bi = "3.5.43", xi = void 0, Si = typeof window < "u" && window.trustedTypes;
if (Si) try {
	xi = /* @__PURE__ */ Si.createPolicy("vue", { createHTML: (e) => e });
} catch {}
var Ci = xi ? (e) => xi.createHTML(e) : (e) => e, wi = "http://www.w3.org/2000/svg", Ti = "http://www.w3.org/1998/Math/MathML", Ei = typeof document < "u" ? document : null, Di = Ei && /* @__PURE__ */ Ei.createElement("template"), Oi = {
	insert: (e, t, n) => {
		t.insertBefore(e, n || null);
	},
	remove: (e) => {
		let t = e.parentNode;
		t && t.removeChild(e);
	},
	createElement: (e, t, n, r) => {
		let i = t === "svg" ? Ei.createElementNS(wi, e) : t === "mathml" ? Ei.createElementNS(Ti, e) : n ? Ei.createElement(e, { is: n }) : Ei.createElement(e);
		return e === "select" && r && r.multiple != null && i.setAttribute("multiple", r.multiple), i;
	},
	createText: (e) => Ei.createTextNode(e),
	createComment: (e) => Ei.createComment(e),
	setText: (e, t) => {
		e.nodeValue = t;
	},
	setElementText: (e, t) => {
		e.textContent = t;
	},
	parentNode: (e) => e.parentNode,
	nextSibling: (e) => e.nextSibling,
	querySelector: (e) => Ei.querySelector(e),
	setScopeId(e, t) {
		e.setAttribute(t, "");
	},
	insertStaticContent(e, t, n, r, i, a) {
		let o = n ? n.previousSibling : t.lastChild;
		if (i && (i === a || i.nextSibling)) for (; t.insertBefore(i.cloneNode(!0), n), i !== a && (i = i.nextSibling););
		else {
			Di.innerHTML = Ci(r === "svg" ? `<svg>${e}</svg>` : r === "mathml" ? `<math>${e}</math>` : e);
			let i = Di.content;
			if (r === "svg" || r === "mathml") {
				let e = i.firstChild;
				for (; e.firstChild;) i.appendChild(e.firstChild);
				i.removeChild(e);
			}
			t.insertBefore(i, n);
		}
		return [o ? o.nextSibling : t.firstChild, n ? n.previousSibling : t.lastChild];
	}
}, ki = /* @__PURE__ */ Symbol("_vtc");
function Ai(e, t, n) {
	let r = e[ki];
	r && (t = (t ? [t, ...r] : [...r]).join(" ")), t == null ? e.removeAttribute("class") : n ? e.setAttribute("class", t) : e.className = t;
}
var ji = /* @__PURE__ */ Symbol("_vod"), Mi = /* @__PURE__ */ Symbol("_vsh"), Ni = /* @__PURE__ */ Symbol(""), Pi = /(?:^|;)\s*display\s*:/;
function Fi(e, t, n) {
	let r = e.style, i = g(n), a = !1;
	if (n && !i) {
		if (t) {
			if (g(t)) for (let e of t.split(";")) {
				let t = e.slice(0, e.indexOf(":")).trim();
				n[t] ?? Li(r, t, "");
			}
			else for (let e in t) n[e] ?? Li(r, e, "");
		}
		for (let i in n) {
			i === "display" && (a = !0);
			let o = n[i];
			o == null ? Li(r, i, "") : Vi(e, i, !g(t) && t ? t[i] : void 0, o) || Li(r, i, o);
		}
	} else if (i) {
		if (t !== n) {
			let e = r[Ni];
			e && (n += ";" + e), r.cssText = n, a = Pi.test(n);
		}
	} else t && e.removeAttribute("style");
	ji in e && (e[ji] = a ? r.display : "", e[Mi] && (r.display = "none"));
}
var Ii = /\s*!important$/;
function Li(e, t, n) {
	if (d(n)) n.forEach((n) => Li(e, t, n));
	else if (n ??= "", t.startsWith("--")) Ii.test(n) ? e.setProperty(t, n.replace(Ii, ""), "important") : e.setProperty(t, n);
	else {
		let r = Bi(e, t);
		Ii.test(n) ? e.setProperty(D(r), n.replace(Ii, ""), "important") : e[r] = n;
	}
}
var Ri = [
	"Webkit",
	"Moz",
	"ms"
], zi = {};
function Bi(e, t) {
	let n = zi[t];
	if (n) return n;
	let r = E(t);
	if (r !== "filter" && r in e) return zi[t] = r;
	r = O(r);
	for (let n = 0; n < Ri.length; n++) {
		let i = Ri[n] + r;
		if (i in e) return zi[t] = i;
	}
	return t;
}
function Vi(e, t, n, r) {
	return e.tagName === "TEXTAREA" && (t === "width" || t === "height") && g(r) && n === r;
}
var Hi = "http://www.w3.org/1999/xlink";
function Ui(e, t, n, r, i, a = I(t)) {
	r && t.startsWith("xlink:") ? n == null ? e.removeAttributeNS(Hi, t.slice(6, t.length)) : e.setAttributeNS(Hi, t, n) : n == null || a && !ue(n) ? e.removeAttribute(t) : e.setAttribute(t, a ? "" : _(n) ? String(n) : n);
}
function Wi(e, t, n, r, i) {
	if (t === "innerHTML" || t === "textContent") {
		n != null && (e[t] = t === "innerHTML" ? Ci(n) : n);
		return;
	}
	let a = e.tagName;
	if (t === "value" && a !== "PROGRESS" && !a.includes("-")) {
		let r = a === "OPTION" ? e.getAttribute("value") || "" : e.value, i = n == null ? e.type === "checkbox" ? "on" : "" : String(n);
		(r !== i || !("_value" in e)) && (e.value = i), n ?? e.removeAttribute(t), e._value = n;
		return;
	}
	let o = !1;
	if (n === "" || n == null) {
		let r = typeof e[t];
		r === "boolean" ? n = ue(n) : n == null && r === "string" ? (n = "", o = !0) : r === "number" && (n = 0, o = !0);
	}
	try {
		e[t] = n;
	} catch {}
	o && e.removeAttribute(i || t);
}
function Gi(e, t, n, r) {
	e.addEventListener(t, n, r);
}
function Ki(e, t, n, r) {
	e.removeEventListener(t, n, r);
}
var qi = /* @__PURE__ */ Symbol("_vei");
function Ji(e, t, n, r, i = null) {
	let a = e[qi] || (e[qi] = {}), o = a[t];
	if (r && o) o.value = r;
	else {
		let [n, s] = Zi(t);
		r ? Gi(e, n, a[t] = ta(r, i), s) : o && (Ki(e, n, o, s), a[t] = void 0);
	}
}
var Yi = /(Once|Passive|Capture)$/, Xi = /^on:?(?:Once|Passive|Capture)$/;
function Zi(e) {
	let t, n;
	for (; (n = e.match(Yi)) && !Xi.test(e);) t ||= {}, e = e.slice(0, e.length - n[1].length), t[n[1].toLowerCase()] = !0;
	return [e[2] === ":" ? e.slice(3) : D(e.slice(2)), t];
}
var Qi = 0, $i = /* @__PURE__ */ Promise.resolve(), ea = () => Qi ||= ($i.then(() => Qi = 0), Date.now());
function ta(e, t) {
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
				e && Kt(e, t, 5, a);
			}
		} else Kt(r, t, 5, [e]);
	};
	return n.value = e, n.attached = ea(), n;
}
var na = (e) => e.charCodeAt(0) === 111 && e.charCodeAt(1) === 110 && e.charCodeAt(2) > 96 && e.charCodeAt(2) < 123, ra = (e, t, n, r, i, s) => {
	let c = i === "svg";
	t === "class" ? Ai(e, r, c) : t === "style" ? Fi(e, n, r) : a(t) ? o(t) || Ji(e, t, n, r, s) : (t[0] === "." ? (t = t.slice(1), 1) : t[0] === "^" ? (t = t.slice(1), 0) : ia(e, t, r, c)) ? (Wi(e, t, r), !e.tagName.includes("-") && (t === "value" || t === "checked" || t === "selected") && Ui(e, t, r, c, s, t !== "value")) : e._isVueCE && (aa(e, t) || e._def.__asyncLoader && (/[A-Z]/.test(t) || !g(r))) ? Wi(e, E(t), r, s, t) : (t === "true-value" ? e._trueValue = r : t === "false-value" && (e._falseValue = r), Ui(e, t, r, c));
};
function ia(e, t, n, r) {
	if (r) return !!(t === "innerHTML" || t === "textContent" || t in e && na(t) && h(n));
	if (t === "spellcheck" || t === "draggable" || t === "translate" || t === "autocorrect" || t === "sandbox" && e.tagName === "IFRAME" || t === "form" || t === "list" && e.tagName === "INPUT" || t === "type" && e.tagName === "TEXTAREA") return !1;
	if (t === "width" || t === "height") {
		let t = e.tagName;
		if (t === "IMG" || t === "VIDEO" || t === "CANVAS" || t === "SOURCE") return !1;
	}
	return na(t) && g(n) ? !1 : t in e;
}
function aa(e, t) {
	let n = e._def.props;
	if (!n) return !1;
	let r = E(t);
	return Array.isArray(n) ? n.some((e) => E(e) === r) : Object.keys(n).some((e) => E(e) === r);
}
var oa = (e) => {
	let t = e.props["onUpdate:modelValue"] || !1;
	return d(t) ? (e) => j(t, e) : t;
};
function sa(e) {
	e.target.composing = !0;
}
function ca(e) {
	let t = e.target;
	t.composing && (t.composing = !1, t.dispatchEvent(new Event("input")));
}
var la = /* @__PURE__ */ Symbol("_assign"), ua = /* @__PURE__ */ Symbol("_initialValue");
function da(e, t, n) {
	return t && (e = e.trim()), n && (e = re(e)), e;
}
var $ = {
	created(e, { modifiers: { lazy: t, trim: n, number: r } }, i) {
		e.parentNode && (e.type === "text" ? e[ua] = e.defaultValue.replace(/[\r\n]/g, "") : e.type === "textarea" && (e[ua] = e.defaultValue.replace(/\r\n?/g, "\n"))), e[la] = oa(i);
		let a = r || i.props && i.props.type === "number";
		Gi(e, t ? "change" : "input", (t) => {
			t.target.composing || e[la](da(e.value, n, a));
		}), (n || a) && Gi(e, "change", () => {
			e.value = da(e.value, n, a);
		}), t || (Gi(e, "compositionstart", sa), Gi(e, "compositionend", ca), Gi(e, "change", ca));
	},
	mounted(e, { value: t, modifiers: { trim: n, number: r } }) {
		let i = t ?? "", a = e[ua];
		delete e[ua], a !== void 0 && (e.type === "text" || e.type === "textarea") && e.value !== a ? e[la](da(e.value, n, r)) : e.value = i;
	},
	beforeUpdate(e, { value: t, oldValue: n, modifiers: { lazy: r, trim: i, number: a } }, o) {
		if (e[la] = oa(o), e.composing) return;
		let s = (a || e.type === "number") && !/^0\d/.test(e.value) ? re(e.value) : e.value, c = t ?? "";
		if (s === c) return;
		let l = e.getRootNode();
		(l instanceof Document || l instanceof ShadowRoot) && l.activeElement === e && e.type !== "range" && (r && t === n || i && e.value.trim() === c) || (e.value = c);
	}
}, fa = {
	deep: !0,
	created(e, t, n) {
		e[la] = oa(n), Gi(e, "change", () => {
			let t = e._modelValue, n = _a(e), r = e.checked, i = e[la];
			if (d(t)) {
				let e = ge(t, n), a = e !== -1;
				if (r && !a) i(t.concat(n));
				else if (!r && a) {
					let n = [...t];
					n.splice(e, 1), i(n);
				}
			} else if (p(t)) {
				let e = new Set(t);
				r ? e.add(n) : e.delete(n), i(e);
			} else i(va(e, r));
		});
	},
	mounted: pa,
	beforeUpdate(e, t, n) {
		e[la] = oa(n), pa(e, t, n);
	}
};
function pa(e, { value: t, oldValue: n }, r) {
	e._modelValue = t;
	let i;
	if (d(t)) i = ge(t, r.props.value) > -1;
	else if (p(t)) i = t.has(r.props.value);
	else {
		if (t === n) return;
		i = he(t, va(e, !0));
	}
	e.checked !== i && (e.checked = i);
}
var ma = {
	deep: !0,
	created(e, { value: t, modifiers: { number: n } }, r) {
		e._modelValue = t, Gi(e, "change", () => {
			let t = Array.prototype.filter.call(e.options, (e) => e.selected).map((e) => n ? re(_a(e)) : _a(e)), r = e.multiple, i = r ? p(e._modelValue) ? new Set(t) : t : t[0], a = e._pendingValue = [r, r ? d(i) ? t.slice() : t : i];
			try {
				e[la](i);
			} finally {
				nn(() => {
					e._pendingValue === a && (e._pendingValue = void 0);
				});
			}
		}), e[la] = oa(r);
	},
	mounted(e, { value: t }) {
		ga(e, t);
	},
	beforeUpdate(e, { value: t }, n) {
		e._modelValue = t, e[la] = oa(n);
	},
	updated(e, { value: t }) {
		let n = e._pendingValue;
		e._pendingValue = void 0, (!n || n[0] !== e.multiple || !ha(t, n[1], n[0])) && ga(e, t);
	}
};
function ha(e, t, n) {
	if (!n || d(e)) return he(e, t);
	if (p(e)) {
		if (e.size !== t.length) return !1;
		for (let n of t) if (!e.has(n)) return !1;
		return !0;
	}
	return !1;
}
function ga(e, t) {
	let n = e.multiple, r = d(t);
	if (!n || r || p(t)) {
		for (let i = 0, a = e.options.length; i < a; i++) {
			let a = e.options[i], o = _a(a);
			if (n) {
				if (r) {
					let e = typeof o;
					a.selected = e === "string" || e === "number" ? t.some((e) => String(e) === String(o)) : ge(t, o) > -1;
				} else a.selected = t.has(o);
			} else if (he(_a(a), t)) {
				e.selectedIndex !== i && (e.selectedIndex = i);
				return;
			}
		}
		!n && e.selectedIndex !== -1 && (e.selectedIndex = -1);
	}
}
function _a(e) {
	return "_value" in e ? e._value : e.value;
}
function va(e, t) {
	let n = t ? "_trueValue" : "_falseValue";
	return n in e ? e[n] : t;
}
var ya = [
	"ctrl",
	"shift",
	"alt",
	"meta"
], ba = {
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
	exact: (e, t) => ya.some((n) => e[`${n}Key`] && !t.includes(n))
}, xa = (e, t) => {
	if (!e) return e;
	let n = e._withMods ||= {}, r = t.join(".");
	return n[r] || (n[r] = ((n, ...r) => {
		for (let e = 0; e < t.length; e++) {
			let r = ba[t[e]];
			if (r && r(n, t)) return;
		}
		return e(n, ...r);
	}));
}, Sa = /* @__PURE__ */ s({ patchProp: ra }, Oi), Ca;
function wa() {
	return Ca ||= yr(Sa);
}
var Ta = ((...e) => {
	let t = wa().createApp(...e), { mount: n } = t;
	return t.mount = (e) => {
		let r = Da(e);
		if (!r) return;
		let i = t._component;
		!h(i) && !i.render && !i.template && (i.template = r.innerHTML), r.nodeType === 1 && (r.textContent = "");
		let a = n(r, !1, Ea(r));
		return r instanceof Element && (r.removeAttribute("v-cloak"), r.setAttribute("data-v-app", "")), a;
	}, t;
});
function Ea(e) {
	if (e instanceof SVGElement) return "svg";
	if (typeof MathMLElement == "function" && e instanceof MathMLElement) return "mathml";
}
function Da(e) {
	return g(e) ? document.querySelector(e) : e;
}
//#endregion
//#region \0plugin-vue:export-helper
var Oa = (e, t) => {
	let n = e.__vccOpts || e;
	for (let [e, r] of t) n[e] = r;
	return n;
}, ka = {};
function Aa(e, t) {
	return Y(), X(J, null, [t[0] ||= Z("main", {
		id: "setup-view",
		class: "setup-shell",
		hidden: ""
	}, [Z("section", {
		class: "setup-aside",
		"aria-labelledby": "setup-title"
	}, [
		Z("div", { class: "brand-lockup" }, [Z("span", {
			class: "brand-mark",
			"aria-hidden": "true"
		}, "GFS"), Z("span", {
			class: "brand-name",
			"data-i18n": "brand.name"
		}, "文件中转台")]),
		Z("div", { class: "setup-statement" }, [
			Z("p", {
				class: "eyebrow",
				"data-i18n": "setup.eyebrow"
			}, "一次性初始化"),
			Z("h1", { id: "setup-title" }, [
				Z("span", { "data-i18n": "setup.titleLine1" }, "创建首个"),
				Z("br"),
				Z("span", { "data-i18n": "setup.titleLine2" }, "管理空间")
			]),
			Z("p", { "data-i18n": "setup.description" }, "创建初始管理员账户。数据库、监听器、TLS、代理和密钥设置仍由运维人员控制。")
		]),
		Z("ol", {
			class: "setup-steps",
			"aria-label": "初始化进度",
			"data-i18n-aria-label": "setup.progressLabel"
		}, [Z("li", { class: "active" }, [
			Z("span", null, "01"),
			Yr(),
			Z("span", { "data-i18n": "setup.progressAdmin" }, "管理员")
		]), Z("li", null, [
			Z("span", null, "02"),
			Yr(),
			Z("span", { "data-i18n": "setup.progressLogin" }, "登录")
		])])
	]), Z("section", {
		class: "setup-card",
		"aria-labelledby": "setup-form-title"
	}, [
		Z("div", null, [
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
		]),
		Z("form", {
			id: "setup-form",
			class: "stacked-form"
		}, [
			Z("label", {
				for: "setup-username",
				"data-i18n": "setup.username"
			}, "管理员用户名"),
			Z("input", {
				id: "setup-username",
				type: "text",
				autocomplete: "username",
				autocapitalize: "none",
				spellcheck: "false",
				required: ""
			}),
			Z("label", {
				for: "setup-password",
				"data-i18n": "common.password"
			}, "密码"),
			Z("input", {
				id: "setup-password",
				type: "password",
				autocomplete: "new-password",
				required: ""
			}),
			Z("label", {
				for: "setup-password-confirm",
				"data-i18n": "setup.confirmPassword"
			}, "确认密码"),
			Z("input", {
				id: "setup-password-confirm",
				type: "password",
				autocomplete: "new-password",
				required: ""
			}),
			Z("label", {
				for: "setup-token",
				"data-i18n": "setup.token"
			}, "初始化令牌"),
			Z("input", {
				id: "setup-token",
				type: "password",
				autocomplete: "off",
				autocapitalize: "none",
				spellcheck: "false",
				inputmode: "text",
				required: ""
			}),
			Z("p", {
				class: "field-hint",
				"data-i18n": "setup.tokenHint"
			}, "43 个字符，使用规范的无填充 base64url 格式。"),
			Z("button", {
				id: "setup-button",
				class: "button button-primary button-wide",
				type: "submit",
				"data-i18n": "setup.createButton"
			}, "创建管理员")
		]),
		Z("p", {
			id: "setup-status",
			class: "status-line",
			role: "status",
			"aria-live": "polite"
		}),
		Z("button", {
			id: "setup-recheck",
			class: "button button-secondary",
			type: "button",
			hidden: "",
			"data-i18n": "setup.recheck"
		}, "复查安装状态")
	])], -1), t[1] ||= Z("main", {
		id: "login-view",
		class: "login-shell",
		hidden: ""
	}, [Z("section", {
		class: "login-intro",
		"aria-labelledby": "login-title"
	}, [
		Z("div", { class: "brand-lockup" }, [Z("span", {
			class: "brand-mark",
			"aria-hidden": "true"
		}, "GFS"), Z("span", {
			class: "brand-name",
			"data-i18n": "brand.name"
		}, "文件中转台")]),
		Z("div", { class: "login-statement" }, [
			Z("p", {
				class: "eyebrow",
				"data-i18n": "login.eyebrow"
			}, "私有文件交换"),
			Z("h1", { id: "login-title" }, [
				Z("span", { "data-i18n": "login.titleLine1" }, "文件流转"),
				Z("br"),
				Z("span", { "data-i18n": "login.titleLine2" }, "控制始终在手")
			]),
			Z("p", { "data-i18n": "login.description" }, "上传任意格式的文件，管理全部资源，并按需创建或撤销分享链接。")
		]),
		Z("p", { class: "system-note" }, [
			Z("span", { "aria-hidden": "true" }),
			Yr(),
			Z("span", { "data-i18n": "login.sessionNote" }, "同源浏览器会话")
		])
	]), Z("section", {
		class: "login-card",
		"aria-labelledby": "sign-in-title"
	}, [
		Z("div", null, [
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
		]),
		Z("form", {
			id: "login-form",
			class: "stacked-form"
		}, [
			Z("label", {
				for: "username",
				"data-i18n": "common.username"
			}, "用户名"),
			Z("input", {
				id: "username",
				name: "username",
				type: "text",
				autocomplete: "username",
				autocapitalize: "none",
				spellcheck: "false",
				required: ""
			}),
			Z("label", {
				for: "password",
				"data-i18n": "common.password"
			}, "密码"),
			Z("input", {
				id: "password",
				name: "password",
				type: "password",
				autocomplete: "current-password",
				required: ""
			}),
			Z("button", {
				id: "login-button",
				class: "button button-primary button-wide",
				type: "submit",
				"data-i18n": "login.button"
			}, "登录")
		]),
		Z("p", {
			id: "login-status",
			class: "status-line",
			role: "status",
			"aria-live": "polite",
			"data-i18n-runtime": "login.checking",
			"data-i18n-values": "{}"
		}, "正在检查会话...")
	])], -1)], 64);
}
var ja = /*#__PURE__*/ Oa(ka, [["render", Aa]]);
//#endregion
//#region src/publications.ts
function Ma(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function Na(e, t) {
	let n = Object.keys(e).sort(), r = [...t].sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function Pa(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function Fa(e) {
	return Number.isSafeInteger(e) && Number(e) >= 0;
}
function Ia(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function La(e, t) {
	return typeof e == "string" && e.length > 0 && [...e].length <= t && e.trim() === e && !/\p{Cc}/u.test(e);
}
function Ra(e, t) {
	return typeof e == "string" && [...e].length <= t && !/\p{Cc}/u.test(e);
}
function za(e) {
	return Ra(e, 1024) && e.length > 0 && e.trim() === e && !/[\\/]/.test(e) && new TextEncoder().encode(e).length <= 1024;
}
function Ba(e, t) {
	let n = new TextEncoder().encode(e), r = new TextEncoder().encode(t);
	for (let e = 0; e < Math.min(n.length, r.length); e++) if (n[e] !== r[e]) return n[e] - r[e];
	return n.length - r.length;
}
function Va(e) {
	let t = Ma(e), n = t?.tags;
	return !!(t && Na(t, [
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
	]) && typeof t.public_id == "string" && /^[A-Za-z0-9_-]{43}$/.test(t.public_id) && za(t.name) && Ra(t.title, 255) && Ra(t.description, 4096) && Array.isArray(n) && n.length <= 100 && n.every((e, t) => La(e, 255) && (t === 0 || Ba(String(n[t - 1]), e) < 0)) && (t.type === "file" || t.type === "text" || t.type === "image") && La(t.publisher, 191) && Fa(t.size_bytes) && Fa(t.view_count) && Fa(t.download_count) && Ia(t.published_at) && t.detail_path === `/r/${t.public_id}` && typeof t.raw_path == "string" && RegExp(`^/u/${t.public_id}/[^/?#]+$`).test(t.raw_path));
}
function Ha(e) {
	if (!Va(e)) throw Error("invalid publication response");
	return e;
}
function Ua(e) {
	let t = Ma(e);
	if (!t || !Na(t, ["publication"])) throw Error("invalid publication response");
	return Ha(t.publication);
}
function Wa(e) {
	let t = Ma(e);
	if (!t || !Na(t, [
		"publications",
		"has_more",
		"next_cursor"
	]) || !Array.isArray(t.publications) || !t.publications.every(Va) || typeof t.has_more != "boolean" || !(t.next_cursor === null || typeof t.next_cursor == "string" && t.next_cursor.length > 0 && t.next_cursor.length <= 4096) || t.has_more !== (typeof t.next_cursor == "string")) throw Error("invalid publication page response");
	return t;
}
function Ga(e, t) {
	let n = Ma(e);
	if (!Pa(t) || !n || !Na(n, [
		"resource_id",
		"publication",
		"active_block"
	]) || n.resource_id !== t) throw Error("invalid publication management response");
	let r = Ma(n.publication);
	if (n.publication !== null && (!r || !Na(r, [
		"id",
		"public_id",
		"state",
		"publisher",
		"view_count",
		"download_count",
		"published_at"
	]) || !Pa(r.id) || typeof r.public_id != "string" || !/^[A-Za-z0-9_-]{43}$/.test(r.public_id) || r.state !== "active" && r.state !== "unpublished" && r.state !== "hidden" || !La(r.publisher, 191) || !Fa(r.view_count) || !Fa(r.download_count) || !Ia(r.published_at))) throw Error("invalid publication management response");
	let i = Ma(n.active_block);
	if (n.active_block !== null && (!i || !Na(i, ["reason", "blocked_at"]) || !La(i.reason, 1024) || !Ia(i.blocked_at)) || r && i) throw Error("invalid publication management response");
	return n;
}
function Ka(e) {
	for (let [t, n] of Object.entries(e)) if (!(t === "q" || t === "tag" || t === "publisher" ? La(n, t === "publisher" ? 191 : 255) && n.isWellFormed() : t === "type" ? [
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
//#endregion
//#region src/stats.ts
function qa(e) {
	return Number.isSafeInteger(e) && Number(e) >= 0;
}
function Ja(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function Ya(e, t) {
	let n = Object.keys(e).sort(), r = [...t].sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function Xa(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function Za(e) {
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
	if (!n || !r || !i.every(qa) || !a.every(qa) || !qa(t?.effective_download_bandwidth_bps) || typeof r.period_start_utc != "string" || typeof r.period_end_utc != "string") throw Error("invalid usage response");
	return t;
}
function Qa(e) {
	let t = Ja(e), n = Ja(t?.storage), r = Ja(t?.monthly_egress);
	if (!t || !Ya(t, ["storage", "monthly_egress"]) || !n || !Ya(n, [
		"committed_bytes",
		"reserved_bytes",
		"committed_count",
		"reserved_count"
	]) || !Object.values(n).every(qa) || !r || !Ya(r, [
		"period_start_utc",
		"period_end_utc",
		"committed_bytes",
		"reserved_bytes"
	]) || !qa(r.committed_bytes) || !qa(r.reserved_bytes) || !Xa(r.period_start_utc) || !Xa(r.period_end_utc) || Date.parse(r.period_start_utc) >= Date.parse(r.period_end_utc)) throw Error("invalid admin stats response");
	return t;
}
function $a(e, t, n) {
	return n === 0 ? null : Math.min(100, Math.round((e + t) / n * 100));
}
function eo(e, t) {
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
//#endregion
//#region src/ImagePreview.vue?vue&type=script&setup=true&lang.ts
var to = { class: "image-preview" }, no = {
	key: 0,
	role: "status"
}, ro = ["src", "alt"], io = /* @__PURE__ */ Cn({
	__name: "ImagePreview",
	props: {
		src: {},
		name: {},
		unavailable: {}
	},
	setup(e) {
		let t = /* @__PURE__ */ G(!1);
		return (n, r) => (Y(), X("div", to, [t.value ? (Y(), X("p", no, R(e.unavailable), 1)) : (Y(), X("img", {
			key: 1,
			src: e.src,
			alt: e.name,
			width: "256",
			height: "256",
			loading: "lazy",
			decoding: "async",
			referrerpolicy: "no-referrer",
			onError: r[0] ||= (e) => t.value = !0
		}, null, 40, ro))]));
	}
});
//#endregion
//#region src/linkTools.ts
async function ao(e) {
	if (navigator.clipboard) try {
		return await navigator.clipboard.writeText(e), !0;
	} catch {}
	let t = document.createElement("textarea");
	t.value = e, t.setAttribute("readonly", ""), t.style.position = "fixed", t.style.opacity = "0", document.body.appendChild(t), t.select();
	try {
		return document.execCommand("copy");
	} catch {
		return !1;
	} finally {
		t.remove();
	}
}
function oo(e, t) {
	let n = t.replaceAll("\\", "\\\\").replaceAll("]", "\\]"), r = e.replaceAll("&", "&amp;").replaceAll("\"", "&quot;").replaceAll("<", "&lt;").replaceAll(">", "&gt;"), i = t.replaceAll("&", "&amp;").replaceAll("\"", "&quot;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
	return {
		url: e,
		markdown: `![${n}](${e})`,
		html: `<img src="${r}" alt="${i}">`,
		bbcode: `[img]${e}[/img]`
	};
}
//#endregion
//#region src/PublicCatalog.vue?vue&type=script&setup=true&lang.ts
var so = {
	key: 0,
	class: "public-catalog"
}, co = { class: "public-catalog-hero" }, lo = { class: "sequence" }, uo = {
	key: 0,
	class: "public-login-link",
	href: "#login-view"
}, fo = {
	key: 0,
	class: "public-detail"
}, po = {
	class: "public-back",
	href: "/"
}, mo = { class: "public-detail-main" }, ho = { class: "public-tags" }, go = { class: "public-facts" }, _o = ["href"], vo = ["aria-label"], yo = ["onClick"], bo = {
	class: "sr-only",
	for: "public-query"
}, xo = ["placeholder", "disabled"], So = {
	class: "sr-only",
	for: "public-tag"
}, Co = ["placeholder", "disabled"], wo = {
	class: "sr-only",
	for: "public-publisher"
}, To = ["placeholder", "disabled"], Eo = {
	class: "sr-only",
	for: "public-type"
}, Do = ["disabled"], Oo = { value: "" }, ko = { value: "image" }, Ao = { value: "file" }, jo = { value: "text" }, Mo = ["disabled", "aria-label"], No = { value: "latest" }, Po = { value: "views" }, Fo = { value: "downloads" }, Io = ["disabled"], Lo = ["disabled"], Ro = ["aria-label"], zo = [
	"aria-pressed",
	"disabled",
	"onClick"
], Bo = {
	key: 0,
	class: "status-line"
}, Vo = {
	key: 1,
	class: "status-line error",
	role: "alert"
}, Ho = {
	key: 2,
	class: "status-line",
	role: "status"
}, Uo = {
	key: 3,
	class: "status-line error",
	role: "alert"
}, Wo = {
	key: 4,
	class: "public-empty"
}, Go = ["href"], Ko = { class: "public-item-type" }, qo = ["disabled"], Jo = /* @__PURE__ */ Cn({
	__name: "PublicCatalog",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(""), r = /* @__PURE__ */ G(""), i = /* @__PURE__ */ G(""), a = /* @__PURE__ */ G(""), o = /* @__PURE__ */ G("latest"), s = /* @__PURE__ */ G("card"), c = [
			"list",
			"card",
			"gallery"
		], l = /* @__PURE__ */ G(!1), u = /* @__PURE__ */ G(!1), d = /* @__PURE__ */ G(!1), f = /* @__PURE__ */ G([]), p = /* @__PURE__ */ G(null), m = /* @__PURE__ */ G(null), h = /^\/r\/([A-Za-z0-9_-]{43})$/.exec(location.pathname)?.[1] ?? "", g = /* @__PURE__ */ G(""), _ = /* @__PURE__ */ G(!!h), v = yi(() => !!h || _.value), y = {
			limit: "24",
			sort: "latest"
		}, b = 0, x = yi(() => t.value === "en" ? {
			view: "View",
			list: "List",
			card: "Cards",
			gallery: "Image gallery",
			previewFailed: "Image preview unavailable.",
			galleryHint: "Gallery uses the image filter. Original-image requests count towards downloads and traffic.",
			copied: "Copied",
			copyFailed: "Copy failed",
			url: "URL",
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
			publisher: "发布者",
			download: "下载",
			back: "返回公开资源",
			viewsLabel: "次浏览",
			downloadsLabel: "次下载"
		});
		function S(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function C(e) {
			_.value = e.detail?.public === !0, v.value || (b++, l.value = !1), _.value && f.value.length === 0 && !m.value && T();
		}
		function w(e) {
			let n = new Date(e);
			return Number.isNaN(n.getTime()) ? "" : new Intl.DateTimeFormat(t.value, { dateStyle: "medium" }).format(n);
		}
		async function ee(e) {
			if (!m.value) return;
			let t = oo(new URL(m.value.raw_path, location.origin).toString(), m.value.name);
			g.value = await ao(t[e]) ? e : "failed";
		}
		async function T(e = !0) {
			if (l.value || !e && !p.value) return;
			let t = { ...y };
			if (e && !h) {
				t = {
					limit: "24",
					sort: o.value
				};
				for (let [e, o] of Object.entries({
					q: n.value,
					tag: r.value,
					type: s.value === "gallery" ? "image" : i.value,
					publisher: a.value
				})) o.trim() && (t[e] = o.trim());
			}
			!e && p.value && (t.cursor = p.value);
			let c = "";
			try {
				c = Ka(t);
			} catch {
				d.value = !0;
				return;
			}
			e && (y = t, f.value = [], p.value = null);
			let g = ++b;
			l.value = !0, u.value = !1, d.value = !1;
			try {
				if (h) {
					let e = await fetch(`/api/v1/publications/${encodeURIComponent(h)}`, {
						credentials: "omit",
						headers: { Accept: "application/json" }
					});
					if (e.status !== 200 || e.headers.get("Content-Type")?.split(";", 1)[0].trim().toLowerCase() !== "application/json") throw Error("detail request failed");
					let t = Ua(await e.json());
					if (t.public_id !== h) throw Error("wrong detail target");
					g === b && (m.value = t);
					return;
				}
				let t = await fetch(`/api/v1/publications?${c}`, {
					credentials: "omit",
					headers: { Accept: "application/json" }
				});
				if (t.status !== 200 || t.headers.get("Content-Type")?.split(";", 1)[0].trim().toLowerCase() !== "application/json") throw Error("list request failed");
				let n = Wa(await t.json());
				if (g !== b) return;
				f.value = e ? n.publications : f.value.concat(n.publications), p.value = n.next_cursor;
			} catch {
				if (g !== b) return;
				m.value = null, u.value = !0;
			} finally {
				g === b && (l.value = !1);
			}
		}
		function te(e) {
			l.value || (s.value = e, e === "gallery" && (i.value = "image"), e === "gallery" && y.type !== "image" && (i.value = "image", T()));
		}
		function E() {
			n.value = "", r.value = "", i.value = "", a.value = "", o.value = "latest", s.value === "gallery" && (s.value = "card"), T();
		}
		return Nn(() => {
			window.addEventListener("gfs:locale", S), window.addEventListener("gfs:session", C), _.value = !!h || document.getElementById("login-view")?.hidden === !1, v.value && T();
		}), Pn(() => {
			b++, window.removeEventListener("gfs:locale", S), window.removeEventListener("gfs:session", C);
		}), (e, h) => v.value ? (Y(), X("main", so, [Z("header", co, [h[7] ||= Z("a", {
			class: "public-wordmark",
			href: "/",
			"aria-label": "GFS"
		}, "GFS", -1), Z("div", null, [
			Z("p", lo, R(x.value.eyebrow), 1),
			Z("h1", null, R(m.value?.title || x.value.title), 1),
			Z("p", null, R(m.value?.description || x.value.intro), 1),
			m.value ? Q("", !0) : (Y(), X("a", uo, R(t.value === "en" ? "Manage files" : "管理文件"), 1))
		])]), m.value ? (Y(), X("article", fo, [
			Z("a", po, R(x.value.back), 1),
			Z("div", mo, [
				Z("p", null, [
					Yr(R(x.value.publisher) + " ", 1),
					Z("strong", null, R(m.value.publisher), 1),
					Yr(" · " + R(w(m.value.published_at)), 1)
				]),
				Z("code", null, R(m.value.name), 1),
				Z("div", ho, [(Y(!0), X(J, null, q(m.value.tags, (e) => (Y(), X("span", { key: e }, R(e), 1))), 128))])
			]),
			Z("dl", go, [
				Z("div", null, [h[8] ||= Z("dt", null, "Size", -1), Z("dd", null, R(zt(eo)(m.value.size_bytes, t.value)), 1)]),
				Z("div", null, [h[9] ||= Z("dt", null, "Views", -1), Z("dd", null, R(m.value.view_count) + " " + R(x.value.viewsLabel), 1)]),
				Z("div", null, [h[10] ||= Z("dt", null, "Downloads", -1), Z("dd", null, R(m.value.download_count) + " " + R(x.value.downloadsLabel), 1)])
			]),
			Z("a", {
				class: "button button-primary public-download",
				href: m.value.raw_path
			}, R(x.value.download), 9, _o),
			m.value.type === "image" ? (Y(), X("div", {
				key: 0,
				class: "public-link-tools",
				"aria-label": x.value.url
			}, [(Y(), X(J, null, q([
				"url",
				"markdown",
				"html",
				"bbcode"
			], (e) => Z("button", {
				key: e,
				class: "button button-quiet",
				type: "button",
				onClick: (t) => ee(e)
			}, R(g.value === e ? x.value.copied : g.value === "failed" ? x.value.copyFailed : x.value[e]), 9, yo)), 64))], 8, vo)) : Q("", !0)
		])) : (Y(), X(J, { key: 1 }, [
			Z("form", {
				class: "public-search",
				role: "search",
				onSubmit: h[5] ||= xa((e) => T(!0), ["prevent"])
			}, [
				Z("label", bo, R(x.value.search), 1),
				K(Z("input", {
					id: "public-query",
					"onUpdate:modelValue": h[0] ||= (e) => n.value = e,
					type: "search",
					placeholder: x.value.search,
					maxlength: "510",
					disabled: l.value
				}, null, 8, xo), [[$, n.value]]),
				Z("label", So, R(x.value.tag), 1),
				K(Z("input", {
					id: "public-tag",
					"onUpdate:modelValue": h[1] ||= (e) => r.value = e,
					type: "search",
					placeholder: x.value.tag,
					maxlength: "510",
					disabled: l.value
				}, null, 8, Co), [[$, r.value]]),
				Z("label", wo, R(x.value.filterPublisher), 1),
				K(Z("input", {
					id: "public-publisher",
					"onUpdate:modelValue": h[2] ||= (e) => a.value = e,
					type: "search",
					placeholder: x.value.filterPublisher,
					maxlength: "382",
					disabled: l.value
				}, null, 8, To), [[$, a.value]]),
				Z("label", Eo, R(x.value.type), 1),
				K(Z("select", {
					id: "public-type",
					"onUpdate:modelValue": h[3] ||= (e) => i.value = e,
					disabled: l.value || s.value === "gallery"
				}, [
					Z("option", Oo, R(x.value.allTypes), 1),
					Z("option", ko, R(x.value.image), 1),
					Z("option", Ao, R(x.value.file), 1),
					Z("option", jo, R(x.value.text), 1)
				], 8, Do), [[ma, i.value]]),
				K(Z("select", {
					id: "public-sort",
					"onUpdate:modelValue": h[4] ||= (e) => o.value = e,
					disabled: l.value,
					"aria-label": t.value === "en" ? "Sort publications" : "公开资源排序"
				}, [
					Z("option", No, R(x.value.latest), 1),
					Z("option", Po, R(x.value.views), 1),
					Z("option", Fo, R(x.value.downloads), 1)
				], 8, Mo), [[ma, o.value]]),
				Z("button", {
					class: "button button-primary",
					type: "submit",
					disabled: l.value
				}, R(x.value.submit), 9, Io),
				Z("button", {
					class: "button button-quiet",
					type: "button",
					disabled: l.value,
					onClick: E
				}, R(x.value.reset), 9, Lo)
			], 32),
			Z("div", {
				class: "resource-views",
				role: "group",
				"aria-label": x.value.view
			}, [(Y(), X(J, null, q(c, (e) => Z("button", {
				key: e,
				class: "button button-quiet",
				type: "button",
				"aria-pressed": s.value === e,
				disabled: l.value,
				onClick: (t) => te(e)
			}, R(x.value[e]), 9, zo)), 64))], 8, Ro),
			s.value === "gallery" ? (Y(), X("p", Bo, R(x.value.galleryHint), 1)) : Q("", !0),
			d.value ? (Y(), X("p", Vo, R(x.value.invalid), 1)) : Q("", !0),
			l.value ? (Y(), X("p", Ho, R(x.value.loading), 1)) : u.value ? (Y(), X("p", Uo, R(x.value.error), 1)) : Q("", !0),
			!l.value && !u.value && f.value.length === 0 ? (Y(), X("p", Wo, R(x.value.empty), 1)) : Q("", !0),
			f.value.length ? (Y(), X("ul", {
				key: 5,
				class: ce(["public-grid", `public-${s.value}`]),
				"aria-live": "polite"
			}, [(Y(!0), X(J, null, q(f.value, (e) => (Y(), X("li", { key: e.public_id }, [Z("a", { href: e.detail_path }, [
				s.value === "gallery" && e.type === "image" ? (Y(), Br(io, {
					key: e.raw_path,
					src: e.raw_path,
					name: e.name,
					unavailable: x.value.previewFailed
				}, null, 8, [
					"src",
					"name",
					"unavailable"
				])) : Q("", !0),
				Z("span", Ko, R(x.value[e.type]), 1),
				Z("h2", null, R(e.title || e.name), 1),
				Z("p", null, R(e.description), 1),
				Z("footer", null, [Z("span", null, R(e.publisher), 1), Z("span", null, R(zt(eo)(e.size_bytes, t.value)), 1)])
			], 8, Go)]))), 128))], 2)) : Q("", !0),
			p.value ? (Y(), X("button", {
				key: 6,
				class: "button button-secondary public-more",
				type: "button",
				disabled: l.value,
				onClick: h[6] ||= (e) => T(!1)
			}, R(x.value.more), 9, qo)) : Q("", !0)
		], 64))])) : Q("", !0);
	}
});
//#endregion
//#region src/resources.ts
function Yo(e, t) {
	return t.action === "recycle" ? e.state === "recycled" : e.state === "active" ? t.action === "move" ? e.folder_id === t.folder_id : t.tag_ids.every((n) => e.tag_ids.includes(n) === (t.action === "add_tags")) : !1;
}
async function Xo(e, t, n, r, i) {
	if (!e.length || e.length > 100 || new Set(e.map((e) => e.id)).size !== e.length || e.some((e) => !$o(e.id))) throw Error("invalid batch targets");
	if (![
		"move",
		"recycle",
		"add_tags",
		"remove_tags"
	].includes(t.action) || (t.action === "move" ? !$o(t.folder_id) : t.action !== "recycle" && (!t.tag_ids.length || t.tag_ids.length > 100 || t.tag_ids.some((e, n) => !$o(e) || n > 0 && e <= t.tag_ids[n - 1])))) throw Error("invalid batch action");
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
				if (e.resource = cs(i, e.id, "active"), !Yo(e.resource, t)) throw Error("unapplied patch");
			} catch {
				throw {
					status: 200,
					code: "response_contract_mismatch"
				};
			}
			e.state = "success";
		} catch (i) {
			if (!r()) break;
			let a = Zo(i), o = typeof a?.status == "number" ? a.status : 0;
			if (e.code = typeof a?.code == "string" ? a.code : "", e.code !== "resource_mutation_busy" && (o === 0 || o >= 500 || e.code === "response_contract_mismatch")) {
				e.state = "uncertain";
				try {
					let i = cs(await n.getResource(e.id), e.id);
					if (!r()) break;
					Yo(i, t) && (e.resource = i, e.state = "success", e.code = "");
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
function Zo(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function Qo(e, t) {
	let n = Object.keys(e).sort(), r = [...t].sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function $o(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function es(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function ts(e, t) {
	return typeof e == "string" && [...e].length <= t && !/\p{Cc}/u.test(e);
}
function ns(e) {
	return ts(e, 1024) && e.length > 0 && e.trim() === e && !/[\\/]/.test(e) && new TextEncoder().encode(e).length <= 1024;
}
function rs(e, t) {
	return ts(e, 255) && e.length > 0 && e.trim() === e && (t || !/[\\/]/.test(e));
}
function is(e, t) {
	let n = new TextEncoder().encode(e), r = new TextEncoder().encode(t);
	for (let e = 0; e < Math.min(n.length, r.length); e++) if (n[e] !== r[e]) return n[e] - r[e];
	return n.length - r.length;
}
function as(e, t) {
	let n = Zo(e), r = [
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
	if (!n || !Qo(n, r) || !$o(n.id) || !$o(n.folder_id) || !ns(n.name) || !ts(n.title, 255) || !ts(n.description, 4096) || !Array.isArray(i) || i.length > 100 || i.some((e, t) => !$o(e) || t > 0 && Number(e) <= Number(i[t - 1])) || n.type !== "file" && n.type !== "text" || n.state !== "active" && n.state !== "recycled" || t !== void 0 && n.state !== t || !Number.isSafeInteger(n.size_bytes) || Number(n.size_bytes) < 0 || !es(n.created_at) || !es(n.updated_at)) throw Error("invalid resource response");
	return n;
}
function os(e) {
	let t = Zo(e);
	if (!t || !Qo(t, [
		"id",
		"parent_id",
		"name",
		"created_at",
		"updated_at"
	]) || !$o(t.id) || !(t.parent_id === null && t.name === null || $o(t.parent_id) && rs(t.name, !1)) || !es(t.created_at) || !es(t.updated_at)) throw Error("invalid folder response");
	return t;
}
function ss(e) {
	let t = Zo(e);
	if (!t || !Qo(t, [
		"id",
		"name",
		"created_at",
		"updated_at"
	]) || !$o(t.id) || !rs(t.name, !0) || !es(t.created_at) || !es(t.updated_at)) throw Error("invalid tag response");
	return t;
}
function cs(e, t, n) {
	let r = Zo(e);
	if (!$o(t) || !r || !Qo(r, ["resource"])) throw Error("invalid resource response");
	let i = as(r.resource, n);
	if (i.id !== t) throw Error("invalid resource response");
	return i;
}
function ls(e, t) {
	let n = Zo(e);
	if (!n || !Qo(n, [
		"resources",
		"has_more",
		"next_cursor"
	]) || !Array.isArray(n.resources) || typeof n.has_more != "boolean" || !(n.next_cursor === null || typeof n.next_cursor == "string" && n.next_cursor.length > 0 && n.next_cursor.length <= 4096) || n.has_more !== (n.next_cursor !== null)) throw Error("invalid resource list response");
	let r = n.resources.map((e) => as(e, t));
	if (new Set(r.map((e) => e.id)).size !== r.length) throw Error("invalid resource list response");
	return {
		resources: r,
		has_more: n.has_more,
		next_cursor: n.next_cursor
	};
}
function us(e, t) {
	let n = Zo(e);
	if (!n || !Qo(n, ["folder"]) || t !== void 0 && !$o(t)) throw Error("invalid folder response");
	let r = os(n.folder);
	if (t !== void 0 && r.id !== t) throw Error("invalid folder response");
	return r;
}
function ds(e) {
	let t = us(e);
	if (t.parent_id !== null || t.name !== null) throw Error("invalid folder response");
	return t;
}
function fs(e, t) {
	let n = Zo(e);
	if (!$o(t) || !n || !Qo(n, ["folders"]) || !Array.isArray(n.folders)) throw Error("invalid folder list response");
	let r = n.folders.map(os);
	if (r.some((e, n) => e.parent_id !== t || e.name === null || n > 0 && is(r[n - 1].name, e.name) >= 0) || new Set(r.map((e) => e.id)).size !== r.length) throw Error("invalid folder list response");
	return r;
}
function ps(e, t) {
	let n = Zo(e);
	if (!n || !Qo(n, ["tag"]) || t !== void 0 && !$o(t)) throw Error("invalid tag response");
	let r = ss(n.tag);
	if (t !== void 0 && r.id !== t) throw Error("invalid tag response");
	return r;
}
function ms(e) {
	let t = Zo(e);
	if (!t || !Qo(t, ["tags"]) || !Array.isArray(t.tags)) throw Error("invalid tag list response");
	let n = t.tags.map(ss);
	if (n.some((e, t) => t > 0 && is(n[t - 1].name, e.name) >= 0) || new Set(n.map((e) => e.id)).size !== n.length) throw Error("invalid tag list response");
	return n;
}
function hs(e, t) {
	let n = Zo(e);
	if (!$o(t) || !n || !Qo(n, ["deleted_tag_id"]) || n.deleted_tag_id !== t) throw Error("invalid tag deletion response");
	return t;
}
function gs(e = {}) {
	let t = new URLSearchParams({
		state: "active",
		limit: "20"
	});
	if (e.folderID !== void 0) {
		if (!$o(e.folderID)) throw Error("invalid resource query");
		t.set("folder_id", String(e.folderID));
	}
	if (e.query !== void 0) {
		if (!rs(e.query, !0)) throw Error("invalid resource query");
		t.set("q", e.query);
	}
	if (e.tagID !== void 0) {
		if (!$o(e.tagID)) throw Error("invalid resource query");
		t.set("tag_id", String(e.tagID));
	}
	if (e.type !== void 0) {
		if (e.type !== "file" && e.type !== "text" && e.type !== "image") throw Error("invalid resource query");
		t.set("type", e.type);
	}
	if (e.cursor !== void 0) {
		if (!e.cursor || e.cursor.length > 4096) throw Error("invalid resource query");
		t.set("cursor", e.cursor);
	}
	return t.toString().replaceAll("+", "%20");
}
//#endregion
//#region src/admin.ts
var _s = [
	"can_login",
	"can_upload_web",
	"can_upload_api",
	"can_publish_public",
	"can_create_private_share",
	"can_share_folder",
	"can_create_api_token"
], vs = [
	"storage_quota_bytes",
	"max_file_size_bytes",
	"max_file_count",
	"monthly_egress_bytes",
	"download_bandwidth_bps",
	"max_share_lifetime_seconds",
	"max_share_downloads"
];
function ys(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function bs(e, t) {
	let n = [...t].sort(), r = Object.keys(e).sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function xs(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function Ss(e) {
	return Number.isSafeInteger(e) && Number(e) >= 0;
}
function Cs(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function ws(e, t) {
	return typeof e == "string" && e.length > 0 && [...e].length <= t && e.trim() === e && !/\p{Cc}/u.test(e);
}
function Ts(e, t) {
	let n = ys(e);
	return !n || !bs(n, [..._s]) || !_s.every((e) => t && n[e] === null || typeof n[e] == "boolean") ? null : n;
}
function Es(e, t) {
	let n = ys(e);
	return !n || !bs(n, [...vs]) || !vs.every((e) => t && n[e] === null || Ss(n[e])) ? null : n;
}
function Ds(e) {
	let t = ys(e);
	return t && bs(t, [
		"id",
		"name",
		"system_key",
		"status",
		"policy_version"
	]) && xs(t.id) && ws(t.name, 255) && (t.system_key === null || t.system_key === "default_admin" || t.system_key === "default_user") && (t.status === "active" || t.status === "disabled") && xs(t.policy_version) ? t : null;
}
function Os(e) {
	let t = ys(e), n = Ts(t?.capabilities, !1), r = Es(t?.numeric_limits, !1);
	if (!t || !bs(t, [
		"id",
		"name",
		"system_key",
		"status",
		"policy_version",
		"capabilities",
		"numeric_limits",
		"created_at",
		"updated_at"
	]) || !xs(t.id) || !ws(t.name, 255) || t.system_key !== null && t.system_key !== "default_admin" && t.system_key !== "default_user" || t.status !== "active" && t.status !== "disabled" || !xs(t.policy_version) || !n || !r || !Cs(t.created_at) || !Cs(t.updated_at)) throw Error("invalid group response");
	return t;
}
function ks(e) {
	let t = ys(e);
	if (!t || !bs(t, [
		"id",
		"username",
		"role",
		"status",
		"group",
		"created_at",
		"updated_at"
	]) || !xs(t.id) || !ws(t.username, 191) || t.role !== "admin" && t.role !== "user" || t.status !== "active" && t.status !== "disabled" || !Ds(t.group) || !Cs(t.created_at) || !Cs(t.updated_at)) throw Error("invalid user response");
	return t;
}
function As(e, t, n) {
	let r = ys(e), i = ys(r?.resource);
	if (!r || !bs(r, [
		"owner_user_id",
		"resource",
		"publication_state"
	]) || !xs(r.owner_user_id) || !xs(i?.id) || n !== void 0 && r.owner_user_id !== n) throw Error("invalid admin resource item");
	let a = cs({ resource: r.resource }, t ?? i.id);
	return {
		owner_user_id: r.owner_user_id,
		resource: a,
		publication_state: Ga(r.publication_state, a.id)
	};
}
function js(e, t = null) {
	let n = ys(e);
	if (!n || !bs(n, [
		"resources",
		"has_more",
		"next_before_id"
	]) || !Array.isArray(n.resources) || typeof n.has_more != "boolean" || !(n.next_before_id === null || xs(n.next_before_id)) || n.has_more !== (n.next_before_id !== null) || n.resources.length > 100) throw Error("invalid admin resource page response");
	let r = n.resources.map((e) => As(e));
	if (t !== null && !xs(t) || r.some((e) => t !== null && e.resource.id >= t) || r.some((e, t) => t > 0 && e.resource.id >= r[t - 1].resource.id) || n.has_more && (r.length === 0 || n.next_before_id !== r.at(-1)?.resource.id)) throw Error("invalid admin resource cursor");
	return {
		resources: r,
		has_more: n.has_more,
		next_before_id: n.next_before_id
	};
}
function Ms(e, t, n, r, i = "", a = t.publication) {
	let o = Ga(e, t.resource_id), s = t.publication, c = o.publication, l = !1;
	if (n === "publish" || n === "clear-publish" ? l = !s && (n === "publish" ? !t.active_block : !!t.active_block) && !o.active_block && !(!c || c.state !== "active" || c.publisher !== r || a && (c.id === a.id || c.public_id === a.public_id)) : n === "clear" ? l = !s && !!t.active_block && !c && !o.active_block : n === "revoke" ? l = !!s && !c && o.active_block?.reason === i : s && c && !t.active_block && !o.active_block && (l = c.id === s.id && c.publisher === s.publisher && c.published_at === s.published_at && (n === "rotate" ? s.state !== "hidden" && c.state === s.state && c.public_id !== s.public_id : c.public_id === s.public_id && (n === "hide" ? s.state === "active" && c.state === "hidden" : s.state === "hidden" && c.state === "active"))), !l) throw Error("publication outcome cannot be verified");
	return o;
}
function Ns(e, t, n) {
	let r = ys(e);
	if (!r || !bs(r, [
		t,
		"has_more",
		"next_before_id"
	]) || !Array.isArray(r[t]) || typeof r.has_more != "boolean" || !(r.next_before_id === null || xs(r.next_before_id)) || r.has_more !== (r.next_before_id !== null)) throw Error("invalid admin page response");
	let i = t === "groups" ? r[t].map(Os) : r[t].map(ks);
	if (n !== null && !xs(n) || i.some((e) => n !== null && e.id >= n) || i.some((e, t) => t > 0 && e.id >= i[t - 1].id) || r.has_more && (i.length === 0 || r.next_before_id !== i.at(-1)?.id)) throw Error("invalid admin page response");
	return {
		[t]: i,
		has_more: r.has_more,
		next_before_id: r.next_before_id
	};
}
function Ps(e, t = null) {
	return Ns(e, "groups", t);
}
function Fs(e, t = null) {
	return Ns(e, "users", t);
}
function Is(e, t) {
	let n = ys(t), r = ys(e);
	return n ? !!r && Object.entries(n).every(([e, t]) => Is(r?.[e], t)) : e === t;
}
function Ls(e, t = {}) {
	let n = ys(e);
	if (!n || !bs(n, ["group"])) throw Error("invalid group response");
	let r = Os(n.group);
	if (!Is(r, t)) throw Error("invalid group target response");
	return r;
}
function Rs(e, t = {}) {
	let n = ys(e);
	if (!n || !bs(n, ["user"])) throw Error("invalid user response");
	let r = ks(n.user);
	if (!Is(r, t)) throw Error("invalid user target response");
	return r;
}
function zs(e, t = {}) {
	let n = ys(e), r = ys(n?.policy_override), i = Ts(r?.capabilities, !0), a = Es(r?.numeric_limits, !0);
	if (!n || !bs(n, ["policy_override"]) || !r || !bs(r, [
		"user_id",
		"policy_version",
		"capabilities",
		"numeric_limits",
		"created_at",
		"updated_at"
	]) || !xs(r.user_id) || !xs(r.policy_version) || !i || !a || !Cs(r.created_at) || !Cs(r.updated_at)) throw Error("invalid policy override response");
	if (!Is(r, t)) throw Error("invalid policy override target response");
	return r;
}
function Bs(e, t) {
	let n = ys(e);
	if (!xs(t) || !n || !bs(n, ["deleted_group_id"]) || n.deleted_group_id !== t) throw Error("invalid group deletion response");
	return t;
}
//#endregion
//#region src/AdminPanel.vue?vue&type=script&setup=true&lang.ts
var Vs = {
	key: 0,
	class: "admin-panel",
	"aria-labelledby": "admin-title"
}, Hs = { class: "admin-heading" }, Us = { class: "sequence" }, Ws = { id: "admin-title" }, Gs = ["disabled"], Ks = {
	key: 1,
	class: "status-line error",
	role: "alert"
}, qs = {
	key: 2,
	class: "status-line error",
	role: "alert"
}, Js = {
	key: 3,
	class: "status-line error",
	role: "alert"
}, Ys = {
	key: 4,
	class: "status-line error",
	role: "alert"
}, Xs = {
	key: 5,
	class: "status-line",
	role: "status"
}, Zs = {
	key: 6,
	class: "admin-stats",
	"aria-labelledby": "admin-stats-title"
}, Qs = { id: "admin-stats-title" }, $s = ["disabled"], ec = { class: "sr-only" }, tc = {
	key: 0,
	class: "admin-card"
}, nc = { class: "admin-note" }, rc = { class: "admin-actions" }, ic = ["disabled"], ac = { class: "admin-grid" }, oc = { class: "admin-card" }, sc = {
	value: "",
	disabled: ""
}, cc = ["value"], lc = ["disabled"], uc = { class: "admin-card" }, dc = { value: "active" }, fc = { value: "disabled" }, pc = { class: "admin-policy" }, mc = ["onUpdate:modelValue"], hc = { class: "admin-limits" }, gc = ["onUpdate:modelValue"], _c = ["disabled"], vc = { class: "admin-card" }, yc = { class: "admin-section-heading" }, bc = {
	key: 0,
	class: "admin-empty"
}, xc = { class: "admin-list" }, Sc = ["onSubmit"], Cc = { class: "admin-identity" }, wc = { class: "admin-inline" }, Tc = ["onUpdate:modelValue"], Ec = ["onUpdate:modelValue"], Dc = { value: "active" }, Oc = { value: "disabled" }, kc = { class: "admin-policy" }, Ac = ["onUpdate:modelValue"], jc = { class: "admin-limits" }, Mc = ["onUpdate:modelValue"], Nc = { class: "admin-actions" }, Pc = ["disabled"], Fc = ["disabled", "onClick"], Ic = {
	key: 1,
	class: "admin-note"
}, Lc = ["disabled"], Rc = { class: "admin-card admin-resources" }, zc = { class: "admin-section-heading" }, Bc = {
	key: 0,
	class: "admin-empty"
}, Vc = { class: "admin-list" }, Hc = ["data-resource-id"], Uc = { class: "admin-identity" }, Wc = { class: "admin-resource-facts" }, Gc = {
	key: 0,
	class: "admin-note"
}, Kc = { key: 1 }, qc = { key: 2 }, Jc = {
	key: 0,
	class: "admin-publication-id"
}, Yc = { class: "admin-actions" }, Xc = ["onClick"], Zc = ["onClick"], Qc = ["onClick"], $c = ["onClick"], el = ["onClick"], tl = ["onClick"], nl = ["onClick"], rl = ["onSubmit"], il = ["onUpdate:modelValue"], al = {
	class: "button button-danger",
	type: "submit",
	"data-govern": "revoke"
}, ol = ["disabled"], sl = { class: "admin-card" }, cl = { class: "admin-section-heading" }, ll = {
	key: 0,
	class: "admin-empty"
}, ul = { class: "admin-list" }, dl = { class: "admin-identity" }, fl = { class: "admin-inline" }, pl = [
	"value",
	"disabled",
	"onChange"
], ml = ["value"], hl = ["disabled", "onClick"], gl = ["disabled", "onClick"], _l = ["disabled"], vl = {
	key: 1,
	class: "admin-card"
}, yl = { class: "admin-section-heading" }, bl = { class: "admin-note" }, xl = { class: "admin-policy admin-override" }, Sl = ["onUpdate:modelValue"], Cl = { value: "" }, wl = { value: "true" }, Tl = { value: "false" }, El = { class: "admin-limits admin-override" }, Dl = ["onUpdate:modelValue", "placeholder"], Ol = { class: "admin-actions" }, kl = ["disabled"], Al = ["disabled"], jl = /* @__PURE__ */ Cn({
	__name: "AdminPanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G(!1), o = /* @__PURE__ */ G(!1), s = /* @__PURE__ */ G(!1), c = /* @__PURE__ */ G(!1), l = /* @__PURE__ */ G(!1), u = null, d = /* @__PURE__ */ G(null), f = /* @__PURE__ */ G(null), p = /* @__PURE__ */ G(!1), m = /* @__PURE__ */ G([]), h = /* @__PURE__ */ G([]), g = /* @__PURE__ */ G(null), _ = /* @__PURE__ */ G(null), v = /* @__PURE__ */ G([]), y = /* @__PURE__ */ G(!1), b = /* @__PURE__ */ G(null), x = /* @__PURE__ */ G({}), S = /* @__PURE__ */ new Map(), C = /* @__PURE__ */ G(!1), w = /* @__PURE__ */ G(!1), ee = /* @__PURE__ */ G(null), T = /* @__PURE__ */ G(null), te = /* @__PURE__ */ G(""), E = /* @__PURE__ */ G(""), ne = /* @__PURE__ */ G({}), D = /* @__PURE__ */ G(ie()), O = /* @__PURE__ */ G({
			username: "",
			password: "",
			group_id: ""
		}), k = /* @__PURE__ */ G(P()), A = 0, j = 0, M = yi(() => t.value === "en" ? {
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
		}), re = yi(() => t.value === "en" ? {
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
		}), N = yi(() => t.value === "en" ? {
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
		function ie() {
			return {
				name: "",
				status: "active",
				capabilities: Object.fromEntries(_s.map((e) => [e, !0])),
				numeric_limits: Object.fromEntries(vs.map((e) => [e, 0]))
			};
		}
		function P() {
			return {
				capabilities: Object.fromEntries(_s.map((e) => [e, ""])),
				numeric_limits: Object.fromEntries(vs.map((e) => [e, ""]))
			};
		}
		function ae(e) {
			return {
				name: e.name,
				status: e.status,
				capabilities: { ...e.capabilities },
				numeric_limits: { ...e.numeric_limits }
			};
		}
		function oe(e, t) {
			E.value = e, te.value = t;
		}
		function F(e) {
			return typeof e == "object" && e && "code" in e && typeof e.code == "string" ? e.code : "";
		}
		function se(e) {
			a.value = e, window.dispatchEvent(new CustomEvent("gfs:admin-busy", { detail: { busy: e } }));
		}
		function le() {
			A++, i.value = !1, se(!1), l.value = !1, u = null, s.value = !1, c.value = !1, p.value = !1, f.value = null, o.value = !1, d.value = null, m.value = [], h.value = [], v.value = [], x.value = {}, S.clear(), g.value = null, _.value = null, C.value = !1, w.value = !1, y.value = !1, ee.value = null, T.value = null, b.value = null, ne.value = {}, D.value = ie(), O.value = {
				username: "",
				password: "",
				group_id: ""
			}, k.value = P(), oe("", "");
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
		async function ue() {
			let e = I(await V(window.gfsAdminAPI.getIndexing()));
			return f.value = e, p.value = !1, e;
		}
		async function de() {
			try {
				await ue();
			} catch {
				f.value = null, p.value = !0;
			}
		}
		async function fe() {
			let e = f.value;
			!e || a.value || l.value || !e.enabled && !window.confirm(M.value.indexingConfirm) || await be(async () => {
				let t = I(await V(window.gfsAdminAPI.setIndexing(!e.enabled, e.version)));
				if (t.enabled === e.enabled || t.version !== e.version + 1) throw Error("invalid indexing response");
				f.value = t;
			}, async () => {
				let t = await ue();
				if (t.enabled !== !e.enabled || t.version !== e.version + 1) throw Error("indexing result uncertain");
			});
		}
		function pe(e) {
			return ne.value[e.id] ?? (ne.value[e.id] = ae(e));
		}
		async function me() {
			if (!n.value || !r.value || i.value || a.value) return;
			let e = A;
			i.value = !0, o.value = !1, c.value = !1;
			try {
				let [t, r, i] = await Promise.all([
					window.gfsAdminAPI.listGroups(null),
					window.gfsAdminAPI.listUsers(null),
					window.gfsAdminAPI.listAdminResources(null).then((e) => js(e)).catch(() => null)
				]), a = Ps(t), o = Fs(r), s = i;
				if (!n.value || e !== A) return;
				m.value = a.groups, h.value = o.users, c.value = !s, s && (v.value = s.resources, U(), y.value = s.has_more, b.value = s.next_before_id), C.value = a.has_more, ee.value = a.next_before_id, w.value = o.has_more, T.value = o.next_before_id, ne.value = Object.fromEntries(m.value.map((e) => [e.id, ae(e)])), g.value && await Ne(g.value), l.value && u && (await u(), e === A && (l.value = !1, u = null, oe("success", M.value.saved)));
			} catch {
				n.value && e === A && (o.value = !0);
			} finally {
				e === A && (i.value = !1);
			}
		}
		async function he() {
			if (!y.value || i.value || a.value) return;
			let e = A, t = b.value;
			i.value = !0, o.value = !1;
			try {
				let n = js(await window.gfsAdminAPI.listAdminResources(t), t);
				if (e !== A) return;
				v.value = [...v.value, ...n.resources], U(), y.value = n.has_more, b.value = n.next_before_id, c.value = !1;
			} catch {
				e === A && (c.value = !0);
			} finally {
				e === A && (i.value = !1);
			}
		}
		async function ge() {
			let e = A, t = ++j;
			s.value = !1;
			try {
				let n = Qa(await window.gfsAdminAPI.stats());
				t === j && e === A && r.value && (d.value = n);
			} catch {
				t === j && e === A && (d.value = null, s.value = !0);
			}
		}
		function L() {
			me(), ge(), de();
		}
		async function _e() {
			if (!C.value || i.value || a.value) return;
			let e = A, t = ee.value;
			i.value = !0, o.value = !1;
			try {
				let n = Ps(await window.gfsAdminAPI.listGroups(t), t);
				if (e !== A) return;
				m.value = [...m.value, ...n.groups], C.value = n.has_more, ee.value = n.next_before_id, n.groups.forEach((e) => pe(e));
			} catch {
				e === A && (o.value = !0);
			} finally {
				e === A && (i.value = !1);
			}
		}
		async function ve() {
			if (!w.value || i.value || a.value) return;
			let e = A, t = T.value;
			i.value = !0, o.value = !1;
			try {
				let n = Fs(await window.gfsAdminAPI.listUsers(t), t);
				if (e !== A) return;
				h.value = [...h.value, ...n.users], w.value = n.has_more, T.value = n.next_before_id;
			} catch {
				e === A && (o.value = !0);
			} finally {
				e === A && (i.value = !1);
			}
		}
		let z = (e) => eo(e, t.value);
		function ye(e) {
			let t = typeof e == "object" && e && "status" in e ? Number(e.status) : 0;
			return ![
				400,
				401,
				403,
				404,
				409,
				429
			].includes(t) || F(e) === "response_contract_mismatch";
		}
		function B() {
			return t.value === "en" ? "Outcome uncertain. Do not repeat the operation. Refresh to verify; creation needs manual reconciliation before starting a new session." : "操作结果不确定，请勿重复提交。刷新复查；创建操作需人工核对后再开始新会话。";
		}
		async function V(e) {
			let t = A, n = await e;
			if (t !== A || !r.value) throw Error("stale administrator session");
			return n;
		}
		async function be(e, t = null) {
			if (!r.value || a.value || i.value || l.value) return;
			let n = A;
			se(!0), o.value = !1, oe("", "");
			try {
				await e(), n === A && oe("success", M.value.saved);
			} catch (e) {
				if (n !== A || !r.value) return;
				if (ye(e)) {
					if (l.value = !0, u = t, oe("error", B()), t) try {
						await t(), n === A && (l.value = !1, u = null, oe("success", M.value.saved));
					} catch {}
				} else oe("error", F(e) === "conflict" ? M.value.conflict : M.value.error);
			} finally {
				n === A && se(!1);
			}
		}
		function xe(e) {
			m.value = m.value.map((t) => t.id === e.id ? e : t), ne.value[e.id] = ae(e);
		}
		function H(e) {
			h.value = h.value.map((t) => t.id === e.id ? e : t), g.value?.id === e.id && (g.value = e);
		}
		function U() {
			for (let e of v.value) e.publication_state.publication && S.set(e.resource.id, { ...e.publication_state.publication });
		}
		function Se(e) {
			v.value = v.value.map((t) => t.resource.id === e.resource.id ? e : t), U();
		}
		async function Ce(e) {
			return As(await V(window.gfsAdminAPI.getAdminResource(e.resource.id)), e.resource.id, e.owner_user_id);
		}
		async function we(e) {
			if (a.value || i.value || l.value) return;
			let t = A;
			i.value = !0;
			try {
				Se(await Ce(e)), c.value = !1;
			} catch {
				t === A && (c.value = !0);
			} finally {
				t === A && (i.value = !1);
			}
		}
		async function Te(e, n) {
			if (a.value || i.value || l.value) return;
			let r = A, o = {
				...e.publication_state,
				publication: e.publication_state.publication ? { ...e.publication_state.publication } : null,
				active_block: e.publication_state.active_block ? { ...e.publication_state.active_block } : null
			}, s = S.get(e.resource.id) ?? null, u = document.getElementById("account-name")?.textContent ?? "", d = x.value[e.resource.id] ?? "";
			if (n === "revoke" && (!d || [...d].length > 1024 || d.trim() !== d || /\p{Cc}/u.test(d))) {
				oe("error", M.value.reason);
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
			let p = (e) => Ms(e, o, n, u, d, s);
			await be(async () => {
				try {
					let t = n === "publish" ? window.gfsAdminAPI.publishResource(e.resource.id) : n === "clear" || n === "clear-publish" ? window.gfsAdminAPI.clearPublicationBlock(e.resource.id, n === "clear-publish") : window.gfsAdminAPI.mutatePublication(o.publication.id, n, d), r = p(await V(t));
					Se({
						...e,
						publication_state: r
					}), delete x.value[e.resource.id];
				} catch (t) {
					if (r === A && F(t) === "conflict") try {
						Se(await Ce(e));
					} catch {
						r === A && (c.value = !0);
					}
					throw t;
				}
			}, async () => {
				let t = await Ce(e);
				if (n === "publish" || n === "clear-publish") throw Se(t), Error("new generation identity was not received; manual reconciliation required");
				p(t.publication_state), Se(t), delete x.value[e.resource.id];
			});
		}
		async function Ee(e) {
			let t = null;
			for (; r.value;) {
				let n = Fs(await V(window.gfsAdminAPI.listUsers(t)), t), r = n.users.find((t) => t.id === e);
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
			await be(async () => {
				let t = Ls(await V(window.gfsAdminAPI.createGroup(e)), {
					...e,
					status: e.status,
					system_key: null,
					policy_version: 1
				});
				m.value = [t, ...m.value.filter((e) => e.id !== t.id)], ne.value[t.id] = ae(t), D.value = ie();
			});
		}
		async function Oe(e) {
			let t = ae({
				...e,
				...pe(e),
				status: pe(e).status
			}), n = {
				...t,
				status: t.status,
				id: e.id,
				system_key: e.system_key,
				policy_version: e.policy_version + 1
			};
			await be(async () => xe(Ls(await V(window.gfsAdminAPI.replaceGroup(e.id, {
				expected_policy_version: e.policy_version,
				...t
			})), n)), async () => xe(Ls(await V(window.gfsAdminAPI.getGroup(e.id)), n)));
		}
		async function ke(e) {
			if (e.system_key || l.value || !window.confirm(t.value === "en" ? `Delete ${e.name}?` : `确定删除 ${e.name}？`)) return;
			let n = () => {
				m.value = m.value.filter((t) => t.id !== e.id);
			}, r = A;
			await be(async () => {
				Bs(await V(window.gfsAdminAPI.deleteGroup(e.id)), e.id), n();
			}, async () => {
				try {
					await V(window.gfsAdminAPI.getGroup(e.id));
				} catch (e) {
					if (r === A && F(e) === "not_found") {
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
			O.value.password = "", await be(async () => {
				let t = Rs(await V(window.gfsAdminAPI.createUser(e)), {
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
			await be(async () => H(Rs(await V(window.gfsAdminAPI.setUserStatus(e.id, t)), n)), async () => {
				H(Rs({ user: await Ee(e.id) }, n));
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
			await be(async () => H(Rs(await V(window.gfsAdminAPI.setUserGroup(e.id, Number(t))), n)), async () => {
				H(Rs({ user: await Ee(e.id) }, n));
			});
		}
		async function Ne(e) {
			let t = A;
			g.value = e, _.value = null;
			try {
				let n = zs(await window.gfsAdminAPI.getOverride(e.id), { user_id: e.id });
				if (t !== A || g.value?.id !== e.id) return;
				k.value = P(), Pe(n);
			} catch {
				t === A && g.value?.id === e.id && (o.value = !0);
			}
		}
		function Pe(e) {
			g.value?.id === e.user_id && (_.value = e, _s.forEach((t) => {
				k.value.capabilities[t] = e.capabilities[t] === null ? "" : String(e.capabilities[t]);
			}), vs.forEach((t) => {
				k.value.numeric_limits[t] = e.numeric_limits[t] === null ? "" : String(e.numeric_limits[t]);
			}));
		}
		async function Fe() {
			let e = g.value, t = _.value;
			if (!e || !t) return;
			let n = Object.fromEntries(_s.map((e) => [e, k.value.capabilities[e] === "" ? null : k.value.capabilities[e] === "true"])), r = Object.fromEntries(vs.map((e) => [e, k.value.numeric_limits[e] === "" ? null : Number(k.value.numeric_limits[e])]));
			if (Object.values(r).some((e) => e !== null && (!Number.isSafeInteger(e) || e < 0))) {
				oe("error", M.value.error);
				return;
			}
			let i = {
				user_id: e.id,
				policy_version: t.policy_version + 1,
				capabilities: n,
				numeric_limits: r
			};
			await be(async () => Pe(zs(await V(window.gfsAdminAPI.replaceOverride(e.id, {
				expected_policy_version: t.policy_version,
				capabilities: n,
				numeric_limits: r
			})), i)), async () => Pe(zs(await V(window.gfsAdminAPI.getOverride(e.id)), i)));
		}
		async function Ie() {
			let e = g.value, t = _.value;
			if (!e || !t) return;
			let n = {
				user_id: e.id,
				capabilities: Object.fromEntries(_s.map((e) => [e, null])),
				numeric_limits: Object.fromEntries(vs.map((e) => [e, null]))
			}, r = (e) => {
				let r = zs(e, n);
				if (r.policy_version <= t.policy_version) throw Error("override version did not advance");
				Pe(r);
			};
			await be(async () => r(await V(window.gfsAdminAPI.clearOverride(e.id))), async () => r(await V(window.gfsAdminAPI.getOverride(e.id))));
		}
		function Le(e) {
			let t = e.detail ?? {};
			n.value = !!t.authenticated, r.value = n.value && t.role === "admin", le(), r.value && L();
		}
		function Re(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		return Nn(() => {
			window.addEventListener("gfs:session", Le), window.addEventListener("gfs:locale", Re), document.getElementById("app-view")?.hidden === !1 && (n.value = !0, r.value = document.body.dataset.role === "admin", r.value && L());
		}), Pn(() => {
			le(), window.removeEventListener("gfs:session", Le), window.removeEventListener("gfs:locale", Re);
		}), (e, t) => r.value ? (Y(), X("section", Vs, [
			Z("header", Hs, [Z("div", null, [
				Z("p", Us, R(M.value.sequence), 1),
				Z("h2", Ws, R(M.value.title), 1),
				Z("p", null, R(M.value.description), 1)
			]), Z("button", {
				class: "button button-quiet",
				type: "button",
				disabled: i.value || a.value,
				onClick: L
			}, R(M.value.refresh), 9, Gs)]),
			te.value ? (Y(), X("p", {
				key: 0,
				class: ce(["status-line", { error: E.value === "error" }]),
				role: "status"
			}, R(te.value), 3)) : Q("", !0),
			o.value ? (Y(), X("p", Ks, R(M.value.error), 1)) : Q("", !0),
			s.value ? (Y(), X("p", qs, R(M.value.siteStats) + ": " + R(M.value.error), 1)) : Q("", !0),
			c.value ? (Y(), X("p", Js, R(M.value.resources) + ": " + R(M.value.error), 1)) : Q("", !0),
			p.value ? (Y(), X("p", Ys, R(M.value.indexing) + ": " + R(M.value.error), 1)) : Q("", !0),
			i.value && !h.value.length && !m.value.length ? (Y(), X("p", Xs, R(M.value.loading), 1)) : Q("", !0),
			d.value ? (Y(), X("section", Zs, [Z("h3", Qs, R(M.value.siteStats), 1), Z("div", null, [Z("article", null, [
				Z("span", null, R(M.value.stored), 1),
				Z("strong", null, R(z(d.value.storage.committed_bytes)), 1),
				Z("small", null, R(d.value.storage.committed_count) + " " + R(M.value.files) + " · " + R(z(d.value.storage.reserved_bytes)) + " " + R(M.value.pending), 1)
			]), Z("article", null, [
				Z("span", null, R(M.value.transfer), 1),
				Z("strong", null, R(z(d.value.monthly_egress.committed_bytes)), 1),
				Z("small", null, R(z(d.value.monthly_egress.reserved_bytes)) + " " + R(M.value.pending), 1)
			])])])) : Q("", !0),
			Z("fieldset", {
				class: "admin-controls",
				disabled: a.value || i.value || l.value
			}, [
				Z("legend", ec, R(M.value.title), 1),
				f.value ? (Y(), X("section", tc, [
					Z("h3", null, R(M.value.indexing), 1),
					Z("p", nc, R(M.value.indexingHint), 1),
					Z("div", rc, [Z("strong", null, R(f.value.enabled ? M.value.active : M.value.disabled), 1), Z("button", {
						class: "button button-secondary",
						type: "button",
						disabled: a.value || i.value || l.value,
						onClick: fe
					}, R(f.value.enabled ? M.value.indexingDisable : M.value.indexingEnable), 9, ic)])
				])) : Q("", !0),
				Z("div", ac, [Z("section", oc, [Z("h3", null, R(M.value.createUser), 1), Z("form", {
					class: "admin-form",
					onSubmit: xa(Ae, ["prevent"])
				}, [
					Z("label", null, [Z("span", null, R(M.value.username), 1), K(Z("input", {
						"onUpdate:modelValue": t[0] ||= (e) => O.value.username = e,
						required: "",
						maxlength: "191"
					}, null, 512), [[
						$,
						O.value.username,
						void 0,
						{ trim: !0 }
					]])]),
					Z("label", null, [Z("span", null, R(M.value.password), 1), K(Z("input", {
						"onUpdate:modelValue": t[1] ||= (e) => O.value.password = e,
						type: "password",
						required: "",
						autocomplete: "new-password"
					}, null, 512), [[$, O.value.password]])]),
					Z("label", null, [Z("span", null, R(M.value.group), 1), K(Z("select", {
						"onUpdate:modelValue": t[2] ||= (e) => O.value.group_id = e,
						required: ""
					}, [Z("option", sc, R(M.value.group), 1), (Y(!0), X(J, null, q(m.value, (e) => (Y(), X("option", {
						key: e.id,
						value: String(e.id)
					}, R(e.name), 9, cc))), 128))], 512), [[ma, O.value.group_id]])]),
					Z("button", {
						class: "button button-primary",
						type: "submit",
						disabled: a.value || i.value
					}, R(M.value.create), 9, lc)
				], 32)]), Z("section", uc, [Z("h3", null, R(M.value.newGroup), 1), Z("form", {
					class: "admin-form",
					onSubmit: xa(De, ["prevent"])
				}, [
					Z("label", null, [Z("span", null, R(M.value.name), 1), K(Z("input", {
						"onUpdate:modelValue": t[3] ||= (e) => D.value.name = e,
						required: "",
						maxlength: "255"
					}, null, 512), [[
						$,
						D.value.name,
						void 0,
						{ trim: !0 }
					]])]),
					Z("label", null, [Z("span", null, R(M.value.status), 1), K(Z("select", { "onUpdate:modelValue": t[4] ||= (e) => D.value.status = e }, [Z("option", dc, R(M.value.active), 1), Z("option", fc, R(M.value.disabled), 1)], 512), [[ma, D.value.status]])]),
					Z("div", pc, [(Y(!0), X(J, null, q(zt(_s), (e) => (Y(), X("label", { key: e }, [K(Z("input", {
						"onUpdate:modelValue": (t) => D.value.capabilities[e] = t,
						type: "checkbox"
					}, null, 8, mc), [[fa, D.value.capabilities[e]]]), Z("span", null, R(re.value[e]), 1)]))), 128))]),
					Z("div", hc, [(Y(!0), X(J, null, q(zt(vs), (e) => (Y(), X("label", { key: e }, [Z("span", null, R(N.value[e]), 1), K(Z("input", {
						"onUpdate:modelValue": (t) => D.value.numeric_limits[e] = t,
						type: "number",
						min: "0"
					}, null, 8, gc), [[
						$,
						D.value.numeric_limits[e],
						void 0,
						{ number: !0 }
					]])]))), 128))]),
					Z("button", {
						class: "button button-primary",
						type: "submit",
						disabled: a.value || i.value
					}, R(M.value.create), 9, _c)
				], 32)])]),
				Z("section", vc, [
					Z("div", yc, [Z("h3", null, R(M.value.groups), 1), Z("span", null, R(m.value.length), 1)]),
					!m.value.length && !i.value ? (Y(), X("p", bc, R(M.value.empty), 1)) : Q("", !0),
					Z("ul", xc, [(Y(!0), X(J, null, q(m.value, (e) => (Y(), X("li", { key: e.id }, [Z("form", {
						class: "admin-group-row",
						onSubmit: xa((t) => Oe(e), ["prevent"])
					}, [
						Z("div", Cc, [Z("strong", null, R(e.name), 1), Z("small", null, "#" + R(e.id) + " · " + R(e.system_key || M.value.policy), 1)]),
						Z("div", wc, [Z("label", null, [Z("span", null, R(M.value.name), 1), K(Z("input", {
							"onUpdate:modelValue": (t) => pe(e).name = t,
							required: "",
							maxlength: "255"
						}, null, 8, Tc), [[
							$,
							pe(e).name,
							void 0,
							{ trim: !0 }
						]])]), Z("label", null, [Z("span", null, R(M.value.status), 1), K(Z("select", { "onUpdate:modelValue": (t) => pe(e).status = t }, [Z("option", Dc, R(M.value.active), 1), Z("option", Oc, R(M.value.disabled), 1)], 8, Ec), [[ma, pe(e).status]])])]),
						Z("div", kc, [(Y(!0), X(J, null, q(zt(_s), (t) => (Y(), X("label", { key: t }, [K(Z("input", {
							"onUpdate:modelValue": (n) => pe(e).capabilities[t] = n,
							type: "checkbox"
						}, null, 8, Ac), [[fa, pe(e).capabilities[t]]]), Z("span", null, R(re.value[t]), 1)]))), 128))]),
						Z("div", jc, [(Y(!0), X(J, null, q(zt(vs), (t) => (Y(), X("label", { key: t }, [Z("span", null, R(N.value[t]), 1), K(Z("input", {
							"onUpdate:modelValue": (n) => pe(e).numeric_limits[t] = n,
							type: "number",
							min: "0"
						}, null, 8, Mc), [[
							$,
							pe(e).numeric_limits[t],
							void 0,
							{ number: !0 }
						]])]))), 128))]),
						Z("div", Nc, [Z("button", {
							class: "button button-secondary",
							type: "submit",
							disabled: a.value || i.value
						}, R(M.value.save), 9, Pc), e.system_key ? (Y(), X("span", Ic, R(M.value.system), 1)) : (Y(), X("button", {
							key: 0,
							class: "button button-quiet",
							type: "button",
							disabled: a.value || i.value,
							onClick: (t) => ke(e)
						}, R(M.value.delete), 9, Fc))])
					], 40, Sc)]))), 128))]),
					C.value ? (Y(), X("button", {
						key: 1,
						class: "button button-secondary",
						type: "button",
						disabled: a.value || i.value,
						onClick: _e
					}, R(M.value.more), 9, Lc)) : Q("", !0)
				]),
				Z("section", Rc, [
					Z("div", zc, [Z("h3", null, R(M.value.resources), 1), Z("span", null, R(v.value.length), 1)]),
					!v.value.length && !i.value ? (Y(), X("p", Bc, R(M.value.empty), 1)) : Q("", !0),
					Z("ul", Vc, [(Y(!0), X(J, null, q(v.value, (e) => (Y(), X("li", {
						key: e.resource.id,
						class: "admin-resource-row",
						"data-resource-id": e.resource.id
					}, [
						Z("div", Uc, [Z("strong", null, R(e.resource.name), 1), Z("small", null, "#" + R(e.resource.id) + " · " + R(e.resource.type) + " · owner #" + R(e.owner_user_id), 1)]),
						Z("div", Wc, [
							Z("span", null, R(e.resource.title || e.resource.description || "—"), 1),
							Z("span", null, R(z(e.resource.size_bytes)), 1),
							Z("span", null, R(e.resource.state === "active" ? M.value.active : M.value.recycled), 1),
							e.publication_state.active_block ? (Y(), X("span", Gc, R(M.value.blocked) + ": " + R(e.publication_state.active_block.reason), 1)) : e.publication_state.publication ? (Y(), X("span", Kc, R(e.publication_state.publication.state === "active" ? M.value.publication : e.publication_state.publication.state === "hidden" ? M.value.hidden : M.value.unpublished), 1)) : (Y(), X("span", qc, R(M.value.noPublication), 1))
						]),
						e.publication_state.publication ? (Y(), X("small", Jc, "Publication #" + R(e.publication_state.publication.id) + " · " + R(e.publication_state.publication.publisher) + " · " + R(e.publication_state.publication.public_id), 1)) : Q("", !0),
						Z("div", Yc, [Z("button", {
							class: "button button-quiet",
							type: "button",
							"data-govern": "read",
							onClick: (t) => we(e)
						}, R(M.value.recheck), 9, Xc), e.publication_state.active_block ? (Y(), X(J, { key: 0 }, [Z("button", {
							class: "button button-secondary",
							type: "button",
							"data-govern": "clear",
							onClick: (t) => Te(e, "clear")
						}, R(M.value.clearBlock), 9, Zc), e.resource.state === "active" ? (Y(), X("button", {
							key: 0,
							class: "button button-secondary",
							type: "button",
							"data-govern": "clear-publish",
							onClick: (t) => Te(e, "clear-publish")
						}, R(M.value.clearPublish), 9, Qc)) : Q("", !0)], 64)) : e.resource.state === "active" ? (Y(), X(J, { key: 1 }, [e.publication_state.publication ? (Y(), X(J, { key: 1 }, [
							e.publication_state.publication.state === "active" ? (Y(), X("button", {
								key: 0,
								class: "button button-secondary",
								type: "button",
								"data-govern": "hide",
								onClick: (t) => Te(e, "hide")
							}, R(M.value.hide), 9, el)) : Q("", !0),
							e.publication_state.publication.state === "hidden" ? (Y(), X("button", {
								key: 1,
								class: "button button-secondary",
								type: "button",
								"data-govern": "unhide",
								onClick: (t) => Te(e, "unhide")
							}, R(M.value.unhide), 9, tl)) : Q("", !0),
							e.publication_state.publication.state === "hidden" ? Q("", !0) : (Y(), X("button", {
								key: 2,
								class: "button button-secondary",
								type: "button",
								"data-govern": "rotate",
								onClick: (t) => Te(e, "rotate")
							}, R(M.value.rotate), 9, nl)),
							Z("form", {
								class: "admin-revoke",
								onSubmit: xa((t) => Te(e, "revoke"), ["prevent"])
							}, [Z("label", null, [Z("span", null, R(M.value.reason), 1), K(Z("input", {
								"onUpdate:modelValue": (t) => x.value[e.resource.id] = t,
								required: "",
								maxlength: "2048"
							}, null, 8, il), [[$, x.value[e.resource.id]]])]), Z("button", al, R(M.value.revoke), 1)], 40, rl)
						], 64)) : (Y(), X("button", {
							key: 0,
							class: "button button-secondary",
							type: "button",
							"data-govern": "publish",
							onClick: (t) => Te(e, "publish")
						}, R(M.value.publish), 9, $c))], 64)) : Q("", !0)])
					], 8, Hc))), 128))]),
					y.value ? (Y(), X("button", {
						key: 1,
						class: "button button-secondary",
						type: "button",
						disabled: a.value || i.value,
						onClick: he
					}, R(M.value.more), 9, ol)) : Q("", !0)
				]),
				Z("section", sl, [
					Z("div", cl, [Z("h3", null, R(M.value.users), 1), Z("span", null, R(h.value.length), 1)]),
					!h.value.length && !i.value ? (Y(), X("p", ll, R(M.value.empty), 1)) : Q("", !0),
					Z("ul", ul, [(Y(!0), X(J, null, q(h.value, (e) => (Y(), X("li", {
						key: e.id,
						class: "admin-user-row"
					}, [Z("div", dl, [Z("strong", null, R(e.username), 1), Z("small", null, "#" + R(e.id) + " · " + R(e.role) + " · " + R(e.status === "active" ? M.value.active : M.value.disabled), 1)]), Z("div", fl, [
						Z("label", null, [Z("span", null, R(M.value.group), 1), Z("select", {
							value: String(e.group.id),
							disabled: a.value || i.value,
							onChange: (t) => Me(e, t.target.value)
						}, [(Y(!0), X(J, null, q(m.value, (e) => (Y(), X("option", {
							key: e.id,
							value: String(e.id)
						}, R(e.name), 9, ml))), 128))], 40, pl)]),
						Z("button", {
							class: "button button-quiet",
							type: "button",
							disabled: a.value || i.value,
							onClick: (t) => je(e)
						}, R(e.status === "active" ? M.value.disable : M.value.enable), 9, hl),
						Z("button", {
							class: "button button-secondary",
							type: "button",
							disabled: a.value || i.value,
							onClick: (t) => Ne(e)
						}, R(M.value.override), 9, gl)
					])]))), 128))]),
					w.value ? (Y(), X("button", {
						key: 1,
						class: "button button-secondary",
						type: "button",
						disabled: a.value || i.value,
						onClick: ve
					}, R(M.value.more), 9, _l)) : Q("", !0)
				]),
				g.value && _.value ? (Y(), X("section", vl, [
					Z("div", yl, [Z("h3", null, R(M.value.override) + ": " + R(g.value.username), 1), Z("span", null, "v" + R(_.value.policy_version), 1)]),
					Z("p", bl, R(M.value.chooseUser), 1),
					Z("div", xl, [(Y(!0), X(J, null, q(zt(_s), (e) => (Y(), X("label", { key: e }, [Z("span", null, R(re.value[e]), 1), K(Z("select", { "onUpdate:modelValue": (t) => k.value.capabilities[e] = t }, [
						Z("option", Cl, R(M.value.inherit), 1),
						Z("option", wl, R(M.value.active), 1),
						Z("option", Tl, R(M.value.disabled), 1)
					], 8, Sl), [[ma, k.value.capabilities[e]]])]))), 128))]),
					Z("div", El, [(Y(!0), X(J, null, q(zt(vs), (e) => (Y(), X("label", { key: e }, [Z("span", null, R(N.value[e]), 1), K(Z("input", {
						"onUpdate:modelValue": (t) => k.value.numeric_limits[e] = t,
						type: "number",
						min: "0",
						placeholder: M.value.inherit
					}, null, 8, Dl), [[$, k.value.numeric_limits[e]]])]))), 128))]),
					Z("div", Ol, [Z("button", {
						class: "button button-primary",
						type: "button",
						disabled: a.value || i.value,
						onClick: Fe
					}, R(M.value.saveOverride), 9, kl), Z("button", {
						class: "button button-quiet",
						type: "button",
						disabled: a.value || i.value,
						onClick: Ie
					}, R(M.value.clearOverride), 9, Al)])
				])) : Q("", !0)
			], 8, $s)
		])) : Q("", !0);
	}
}), Ml = {
	class: "library-panel",
	"aria-labelledby": "library-title"
}, Nl = { class: "library-heading" }, Pl = { class: "sequence" }, Fl = { id: "library-title" }, Il = ["disabled"], Ll = ["role"], Rl = {
	key: 1,
	class: "status-line",
	role: "status"
}, zl = { class: "library-current" }, Bl = ["aria-label"], Vl = ["disabled"], Hl = ["disabled", "onClick"], Ul = ["disabled"], Wl = { class: "library-folders" }, Gl = {
	key: 0,
	class: "library-empty"
}, Kl = { class: "folder-grid" }, ql = ["disabled", "onClick"], Jl = ["disabled"], Yl = ["value"], Xl = ["disabled"], Zl = ["disabled"], Ql = { value: "" }, $l = { value: "image" }, eu = { value: "file" }, tu = { value: "text" }, nu = { value: null }, ru = ["value"], iu = ["disabled"], au = ["disabled"], ou = {
	class: "tag-manager",
	"aria-labelledby": "tag-manager-title"
}, su = { id: "tag-manager-title" }, cu = ["aria-label"], lu = ["disabled"], uu = {
	key: 0,
	class: "library-empty"
}, du = ["aria-label"], fu = ["disabled", "onClick"], pu = ["disabled", "onClick"], mu = ["disabled", "onClick"], hu = {
	class: "library-resources",
	"aria-labelledby": "resource-list-title"
}, gu = { id: "resource-list-title" }, _u = ["aria-label"], vu = [
	"aria-pressed",
	"disabled",
	"onClick"
], yu = {
	key: 0,
	class: "library-empty"
}, bu = { class: "resource-selection" }, xu = ["disabled"], Su = ["disabled"], Cu = { role: "status" }, wu = ["disabled"], Tu = ["value"], Eu = { key: 0 }, Du = ["disabled"], Ou = ["value"], ku = { key: 1 }, Au = ["value", "disabled"], ju = {
	key: 2,
	class: "batch-confirmation",
	role: "alert"
}, Mu = ["disabled"], Nu = {
	key: 2,
	class: "batch-results",
	"aria-live": "polite"
}, Pu = ["data-state"], Fu = { key: 0 }, Iu = {
	key: 3,
	class: "status-line",
	role: "status"
}, Lu = {
	key: 4,
	class: "library-empty"
}, Ru = { class: "resource-checkbox" }, zu = [
	"checked",
	"disabled",
	"onChange"
], Bu = ["onSubmit"], Vu = ["onUpdate:modelValue"], Hu = ["onUpdate:modelValue"], Uu = { class: "wide" }, Wu = ["onUpdate:modelValue"], Gu = ["onUpdate:modelValue"], Ku = ["value"], qu = { class: "wide" }, Ju = ["onUpdate:modelValue", "value"], Yu = { class: "wide resource-actions" }, Xu = ["disabled"], Zu = ["onClick"], Qu = { class: "resource-identity" }, $u = { key: 0 }, ed = { class: "resource-facts" }, td = { class: "resource-actions" }, nd = ["href", "download"], rd = ["onClick"], id = ["disabled", "onClick"], ad = ["disabled", "onClick"], od = ["disabled"], sd = {
	key: 0,
	class: "publication-manager",
	"aria-labelledby": "publication-manager-title"
}, cd = { id: "publication-manager-title" }, ld = { class: "publication-targets" }, ud = [
	"aria-pressed",
	"disabled",
	"onClick"
], dd = {
	key: 0,
	class: "status-line",
	role: "status"
}, fd = {
	key: 0,
	class: "publication-block",
	role: "status"
}, pd = ["datetime"], md = {
	key: 1,
	class: "publication-state"
}, hd = {
	key: 0,
	class: "publication-links"
}, gd = ["href"], _d = ["href"], vd = { class: "publication-actions" }, yd = ["disabled"], bd = ["disabled"], xd = ["disabled"], Sd = {
	key: 2,
	class: "publication-private"
}, Cd = ["disabled"], wd = /* @__PURE__ */ Cn({
	__name: "LibraryPanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G("list"), o = [
			"list",
			"card",
			"gallery"
		], s = /* @__PURE__ */ G(!1), c = /* @__PURE__ */ G(null), l = /* @__PURE__ */ G([]), u = /* @__PURE__ */ G([]), d = /* @__PURE__ */ G([]), f = /* @__PURE__ */ G([]), p = /* @__PURE__ */ G([]), m = /* @__PURE__ */ G(null), h = /* @__PURE__ */ G(!1), g = /* @__PURE__ */ G(""), _ = /* @__PURE__ */ G(""), v = /* @__PURE__ */ G(null), y = /* @__PURE__ */ G(""), b = /* @__PURE__ */ G(""), x = /* @__PURE__ */ G(""), S = /* @__PURE__ */ G(""), C = /* @__PURE__ */ G(null), w = /* @__PURE__ */ G(""), ee = /* @__PURE__ */ G(null), T = /* @__PURE__ */ G(""), te = /* @__PURE__ */ G(null), E = /* @__PURE__ */ G(null), ne = /* @__PURE__ */ G(null), D = /* @__PURE__ */ G([]), O = /* @__PURE__ */ G([]), k = /* @__PURE__ */ G([]), A = /* @__PURE__ */ G(null), j = /* @__PURE__ */ G(null), M = /* @__PURE__ */ G(!1), re = /* @__PURE__ */ G([]), N = /* @__PURE__ */ Tt(/* @__PURE__ */ new Map()), ie = /* @__PURE__ */ G([]), P = /* @__PURE__ */ G("move"), ae = /* @__PURE__ */ G(null), oe = /* @__PURE__ */ G([]), F = /* @__PURE__ */ G(!1), se = /* @__PURE__ */ G([]), le = /* @__PURE__ */ G([]), I = 0, ue = 0, de = 0, fe = 0, pe = !1, me = !1, he = {}, ge = /* @__PURE__ */ G(!1), L = yi(() => l.value.at(-1) ?? c.value), _e = yi(() => p.value.filter((e) => ie.value.includes(e.id))), ve = yi(() => _e.value.length > 0 && _e.value.length <= 100 && !_e.value.some((e) => D.value.includes(e.id)) && (P.value === "recycle" || P.value === "move" ? P.value === "recycle" || ae.value !== null : oe.value.length > 0 && oe.value.length <= 100)), z = yi(() => t.value === "en" ? {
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
		function ye(e, t) {
			let n = e;
			for (let [e, r] of Object.entries(t)) n = n.replaceAll(`{${e}}`, String(r));
			return n;
		}
		function B(e) {
			return e < 1024 ? `${e} B` : e < 1048576 ? `${(e / 1024).toFixed(1)} KiB` : e < 1073741824 ? `${(e / 1048576).toFixed(1)} MiB` : `${(e / 1073741824).toFixed(1)} GiB`;
		}
		function V(e) {
			return typeof e == "object" && e && "status" in e && Number.isInteger(e.status) ? Number(e.status) : 0;
		}
		function be(e) {
			return typeof e == "object" && e && "code" in e && typeof e.code == "string" ? e.code : "";
		}
		function xe(e) {
			return be(e) !== "resource_mutation_busy" && ([
				0,
				502,
				503,
				504
			].includes(V(e)) || be(e) === "response_contract_mismatch");
		}
		function H(e, t = "") {
			y.value = e, b.value = t;
		}
		function U(e) {
			s.value = e, window.dispatchEvent(new CustomEvent("gfs:library-busy", { detail: { busy: e } }));
		}
		function Se(e) {
			let t = new Map(d.value.map((e) => [e.id, e]));
			for (let n of e) t.set(n.id, n);
			d.value = [...t.values()];
		}
		function Ce() {
			L.value && window.dispatchEvent(new CustomEvent("gfs:library-context", { detail: {
				folderID: L.value.id,
				folders: d.value,
				tags: f.value
			} }));
		}
		async function we(e = !1) {
			if (!n.value || !L.value || i.value) return !1;
			let t = I, r = ++ue, o = e ? {
				...he,
				cursor: m.value ?? void 0
			} : {
				folderID: L.value.id,
				query: g.value || void 0,
				tagID: v.value ?? void 0,
				type: a.value === "gallery" ? "image" : _.value || void 0
			};
			i.value = !0, e || (Je(), a.value === "gallery" && (p.value = []), m.value = null, h.value = !1, ge.value = !1);
			try {
				let i = ls(await window.gfsLibraryAPI.listResources(gs(o)), "active");
				if (!n.value || t !== I || r !== ue) return !1;
				if (e) {
					let e = new Set(p.value.map((e) => e.id));
					if (i.resources.some((t) => e.has(t.id))) throw Error("duplicate Resource page");
					p.value = [...p.value, ...i.resources];
				} else p.value = i.resources, A.value && (A.value = i.resources.find((e) => e.id === A.value?.id) ?? null, A.value || (fe++, j.value = null, M.value = !1));
				return m.value = i.next_cursor, h.value = i.has_more, e || (he = o, ge.value = o.type === "image"), window.dispatchEvent(new Event("gfs:resources-changed")), !0;
			} catch {
				return t === I && r === ue && H("error", z.value.failed), !1;
			} finally {
				t === I && r === ue && (i.value = !1);
			}
		}
		function Te(e) {
			r.value || i.value || s.value || (a.value = e, e === "gallery" && (_.value = "image"), e === "gallery" && !ge.value && (_.value = "image", we()));
		}
		function Ee() {
			s.value || i.value || r.value || (g.value = "", _.value = "", v.value = null, a.value === "gallery" && (a.value = "list"), we());
		}
		async function De(e, t) {
			if (!n.value) return !1;
			Je();
			let a = I, o = ++de;
			ue++, i.value = !1, r.value = !0, H("", "");
			try {
				let [r, i] = await Promise.all([window.gfsLibraryAPI.listFolders(e.id).then((t) => fs(t, e.id)), window.gfsLibraryAPI.listTags().then(ms)]);
				return !n.value || a !== I || o !== de || (l.value = t, u.value = r, f.value = i, p.value = [], fe++, A.value = null, j.value = null, M.value = !1, m.value = null, h.value = !1, S.value = e.name ?? "", C.value = e.parent_id, Se([
					e,
					...t,
					...r
				]), Ce(), !await we(!1)) ? !1 : (pe = !1, me = !1, D.value = [...le.value], O.value = [], k.value = [], !0);
			} catch {
				return a === I && o === de && H("error", z.value.failed), !1;
			} finally {
				a === I && o === de && (r.value = !1);
			}
		}
		async function Oe() {
			let e = I;
			r.value = !0, H("", "");
			try {
				let t = ds(await window.gfsLibraryAPI.root());
				if (!n.value || e !== I) return;
				c.value = t, d.value = [t], l.value = [], await De(t, []);
			} catch {
				n.value && e === I && H("error", z.value.failed);
			} finally {
				e === I && (r.value = !1);
			}
		}
		async function ke(e) {
			await De(e, [...l.value, e]);
		}
		async function Ae(e) {
			let t = e < 0 ? c.value : l.value[e];
			t && await De(t, e < 0 ? [] : l.value.slice(0, e + 1));
		}
		async function je() {
			if (!L.value || s.value || pe) return;
			let e = I;
			U(!0);
			try {
				let t = us(await window.gfsLibraryAPI.createFolder({
					name: x.value,
					parent_id: L.value.id
				}));
				if (!n.value || e !== I) return;
				x.value = "", Se([t]), await De(L.value, [...l.value]), H("success", z.value.created);
			} catch (t) {
				if (!n.value || e !== I) return;
				xe(t) ? (pe = !0, H("uncertain", z.value.uncertain)) : H("error", z.value.failed);
			} finally {
				e === I && U(!1);
			}
		}
		async function Me() {
			if (!L.value || L.value.parent_id === null || C.value === null || s.value || k.value.includes(L.value.id)) return;
			let e = L.value, t = {
				name: S.value,
				parent_id: C.value
			}, r = I;
			U(!0);
			try {
				if (us(await window.gfsLibraryAPI.replaceFolder(e.id, t), e.id), !n.value || r !== I) return;
				S.value = "", await Oe(), H("success", z.value.saved);
			} catch (i) {
				if (!n.value || r !== I) return;
				if (xe(i)) {
					try {
						let n = us(await window.gfsLibraryAPI.getFolder(e.id), e.id);
						if (n.name === t.name && n.parent_id === t.parent_id) {
							await Oe(), H("success", z.value.saved);
							return;
						}
					} catch {}
					k.value = [.../* @__PURE__ */ new Set([...k.value, e.id])], H("uncertain", z.value.uncertain);
				} else H("error", z.value.failed);
			} finally {
				r === I && U(!1);
			}
		}
		async function Ne() {
			if (s.value || me) return;
			let e = I;
			U(!0);
			try {
				let t = ps(await window.gfsLibraryAPI.createTag({ name: w.value }));
				if (!n.value || e !== I) return;
				w.value = "", f.value = [...f.value, t], Ce(), H("success", z.value.created);
			} catch (t) {
				if (!n.value || e !== I) return;
				xe(t) ? (me = !0, H("uncertain", z.value.uncertain)) : H("error", z.value.failed);
			} finally {
				e === I && U(!1);
			}
		}
		function Pe(e) {
			ee.value = e.id, T.value = e.name, te.value = null;
		}
		async function Fe(e) {
			if (s.value || O.value.includes(e.id)) return;
			let t = T.value, r = I;
			U(!0);
			try {
				let i = ps(await window.gfsLibraryAPI.replaceTag(e.id, { name: t }), e.id);
				if (!n.value || r !== I) return;
				ee.value = null, f.value = f.value.map((t) => t.id === e.id ? i : t), Ce(), await we(!1), H("success", z.value.saved);
			} catch (i) {
				if (!n.value || r !== I) return;
				if (xe(i)) {
					try {
						if (ps(await window.gfsLibraryAPI.getTag(e.id), e.id).name === t) {
							ee.value = null, f.value = ms(await window.gfsLibraryAPI.listTags()), Ce(), H("success", z.value.saved);
							return;
						}
					} catch {}
					O.value = [.../* @__PURE__ */ new Set([...O.value, e.id])], H("uncertain", z.value.uncertain);
				} else H("error", z.value.failed);
			} finally {
				r === I && U(!1);
			}
		}
		async function Ie(e) {
			if (te.value !== e.id) {
				te.value = e.id;
				return;
			}
			te.value = null;
			let t = I;
			O.value = [.../* @__PURE__ */ new Set([...O.value, e.id])], U(!0);
			let r = () => {
				O.value = O.value.filter((t) => t !== e.id);
				for (let t of N.values()) t.tag_ids = t.tag_ids.filter((t) => t !== e.id);
				v.value === e.id && (v.value = null), f.value = f.value.filter((t) => t.id !== e.id), Ce();
			};
			try {
				if (hs(await window.gfsLibraryAPI.deleteTag(e.id), e.id), !n.value || t !== I) return;
				r(), await we(!1), H("success", z.value.removed);
			} catch (i) {
				if (!n.value || t !== I) return;
				if (V(i) === 404 || be(i) === "not_found") {
					r(), await we(!1), H("success", z.value.removed);
					return;
				}
				if (xe(i)) {
					try {
						await window.gfsLibraryAPI.getTag(e.id);
					} catch (e) {
						if (V(e) === 404 || be(e) === "not_found") {
							r(), await we(!1), H("success", z.value.removed);
							return;
						}
					}
					H("uncertain", z.value.uncertain);
				} else O.value = O.value.filter((t) => t !== e.id), H("error", z.value.failed);
			} finally {
				t === I && U(!1);
			}
		}
		function Le(e) {
			E.value = e.id, ne.value = null, N.set(e.id, {
				folder_id: e.folder_id,
				name: e.name,
				title: e.title,
				description: e.description,
				tag_ids: [...e.tag_ids]
			});
		}
		function Re(e) {
			return window.gfsLibraryAPI.downloadURL(e);
		}
		function ze(e) {
			window.gfsLibraryAPI.openShares(e);
		}
		function Be() {
			L.value && window.gfsLibraryAPI.openFolderShares(L.value);
		}
		async function Ve(e) {
			if (s.value) return;
			let t = I, r = ++fe;
			A.value = e, j.value = null, M.value = !0;
			try {
				let i = Ga(await window.gfsLibraryAPI.getPublication(e.id), e.id);
				if (!n.value || t !== I || r !== fe || A.value?.id !== e.id) return;
				j.value = i, re.value = re.value.filter((t) => t !== e.id);
			} catch {
				n.value && t === I && r === fe && A.value?.id === e.id && H("error", z.value.failed);
			} finally {
				t === I && r === fe && A.value?.id === e.id && (M.value = !1);
			}
		}
		function He(e, t, n) {
			let r = t.publication, i = n.publication;
			if (e === "publish") return r === null && t.active_block === null && i?.state === "active" && i.view_count === 0 && i.download_count === 0 && n.active_block === null;
			if (!r || !i || i.id !== r.id) return !1;
			let a = i.public_id === r.public_id && i.publisher === r.publisher && i.view_count >= r.view_count && i.download_count >= r.download_count && i.published_at === r.published_at;
			return e === "unpublish" ? r.state === "active" && i.state === "unpublished" && a : e === "republish" ? r.state === "unpublished" && i.state === "active" && a : (r.state === "active" || r.state === "unpublished") && i.public_id !== r.public_id && i.state === r.state && i.publisher === r.publisher && i.view_count >= r.view_count && i.download_count >= r.download_count && i.published_at === r.published_at;
		}
		function Ue(e) {
			return e === "active" ? z.value.active : e === "unpublished" ? z.value.unpublished : z.value.hidden;
		}
		function We() {
			let e = j.value?.publication;
			if (!e || !A.value) return "";
			let t = A.value.name;
			return `/u/${e.public_id}/${t === "." || t === ".." ? "file" : encodeURIComponent(t)}`;
		}
		async function Ge(e) {
			let t = A.value, r = j.value;
			if (!t || !r || s.value || re.value.includes(t.id)) return;
			let i = I, a = r.publication?.id;
			U(!0);
			try {
				let o = e === "publish" ? await window.gfsLibraryAPI.publish(t.id) : e === "unpublish" && a ? await window.gfsLibraryAPI.unpublish(a) : e === "republish" && a ? await window.gfsLibraryAPI.republish(a) : e === "rotate" && a ? await window.gfsLibraryAPI.rotatePublication(a) : null;
				if (o === null) throw Error("invalid Publication action");
				let s;
				try {
					s = Ga(o, t.id);
				} catch {
					throw {
						status: 200,
						code: "response_contract_mismatch"
					};
				}
				if (!He(e, r, s)) throw {
					status: 200,
					code: "response_contract_mismatch"
				};
				if (!n.value || i !== I || A.value?.id !== t.id) return;
				j.value = s, H("success", z.value.publicationSaved);
			} catch (a) {
				if (!n.value || i !== I || A.value?.id !== t.id) return;
				if (xe(a) || V(a) === 500) {
					try {
						let a = Ga(await window.gfsLibraryAPI.getPublication(t.id), t.id);
						if (!n.value || i !== I || A.value?.id !== t.id) return;
						if (j.value = a, He(e, r, a)) {
							H("success", z.value.publicationSaved);
							return;
						}
					} catch {}
					re.value = [.../* @__PURE__ */ new Set([...re.value, t.id])], H("uncertain", z.value.uncertain);
				} else {
					if (V(a) === 409) try {
						let e = Ga(await window.gfsLibraryAPI.getPublication(t.id), t.id);
						n.value && i === I && A.value?.id === t.id && (j.value = e);
					} catch {}
					H("error", z.value.failed);
				}
			} finally {
				i === I && U(!1);
			}
		}
		async function Ke(e) {
			let t = N.get(e.id);
			if (!t || s.value || D.value.includes(e.id)) return;
			let r = {
				...t,
				tag_ids: [...t.tag_ids].sort((e, t) => e - t)
			}, i = I;
			U(!0);
			try {
				if (cs(await window.gfsLibraryAPI.replaceResource(e.id, r), e.id, "active"), !n.value || i !== I) return;
				E.value = null, N.delete(e.id), await we(!1), H("success", z.value.saved);
			} catch (t) {
				if (!n.value || i !== I) return;
				if (xe(t)) {
					try {
						let t = cs(await window.gfsLibraryAPI.getResource(e.id), e.id, "active");
						if (t.folder_id === r.folder_id && t.name === r.name && t.title === r.title && t.description === r.description && t.tag_ids.join() === r.tag_ids.join()) {
							E.value = null, N.delete(e.id), await we(!1), H("success", z.value.saved);
							return;
						}
					} catch {}
					D.value = [.../* @__PURE__ */ new Set([...D.value, e.id])], H("uncertain", z.value.uncertain);
				} else H("error", z.value.failed);
			} finally {
				i === I && U(!1);
			}
		}
		async function qe(e) {
			if (s.value || D.value.includes(e.id)) return;
			if (ne.value !== e.id) {
				ne.value = e.id, E.value = null;
				return;
			}
			ne.value = null;
			let t = I, r = () => {
				p.value = p.value.filter((t) => t.id !== e.id), A.value?.id === e.id && (fe++, A.value = null, j.value = null, M.value = !1), window.dispatchEvent(new Event("gfs:recycle-changed"));
			};
			U(!0);
			try {
				if (await window.gfsLibraryAPI.recycle(e.id), !n.value || t !== I) return;
				r(), window.dispatchEvent(new Event("gfs:resources-changed")), H("success", z.value.recycled);
			} catch (i) {
				if (!n.value || t !== I) return;
				if (xe(i) || V(i) === 409) {
					try {
						if (cs(await window.gfsLibraryAPI.getResource(e.id), e.id).state === "recycled") {
							r(), H("success", z.value.recycled);
							return;
						}
						D.value = D.value.filter((t) => t !== e.id);
					} catch (t) {
						if (V(t) === 404 || be(t) === "not_found") {
							r(), H("success", z.value.recycled);
							return;
						}
						D.value = [.../* @__PURE__ */ new Set([...D.value, e.id])];
					}
					H("uncertain", z.value.uncertain);
				} else H("error", z.value.failed);
			} finally {
				t === I && U(!1);
			}
		}
		function Je() {
			ie.value = [], F.value = !1;
		}
		function Ye(e, t) {
			s.value || (ie.value = t ? [.../* @__PURE__ */ new Set([...ie.value, e])] : ie.value.filter((t) => t !== e), F.value = !1);
		}
		async function Xe() {
			if (!n.value || s.value || r.value || i.value || !ve.value) return;
			if (P.value === "recycle" && !F.value) {
				F.value = !0;
				return;
			}
			let e = [..._e.value], t = P.value === "recycle" ? { action: "recycle" } : P.value === "move" ? {
				action: "move",
				folder_id: ae.value
			} : {
				action: P.value,
				tag_ids: [...oe.value].sort((e, t) => e - t)
			}, a = I;
			F.value = !1, E.value = null, N.clear(), U(!0), se.value = e.map(({ id: e, name: t }) => ({
				id: e,
				name: t,
				state: "not_run",
				code: ""
			}));
			try {
				if (await Xo(e, t, window.gfsLibraryAPI, () => n.value && a === I, (e) => {
					se.value = e;
				}), !n.value || a !== I) return;
				for (let e of se.value) e.state === "uncertain" && (le.value = [.../* @__PURE__ */ new Set([...le.value, e.id])], D.value = [.../* @__PURE__ */ new Set([...D.value, e.id])]), e.state === "success" && (ie.value = ie.value.filter((t) => t !== e.id), t.action === "recycle" || e.resource && e.resource.folder_id !== L.value?.id || e.resource && he.tagID !== void 0 && !e.resource.tag_ids.includes(he.tagID) ? p.value = p.value.filter((t) => t.id !== e.id) : e.resource && (p.value = p.value.map((t) => t.id === e.id ? e.resource : t)), A.value?.id === e.id && (fe++, A.value = null, j.value = null, M.value = !1));
				window.dispatchEvent(new Event("gfs:resources-changed")), t.action === "recycle" && window.dispatchEvent(new Event("gfs:recycle-changed")), H(se.value.some((e) => e.state === "uncertain") ? "uncertain" : se.value.some((e) => e.state !== "success") ? "error" : "success", z.value.batchFinished);
			} finally {
				a === I && U(!1);
			}
		}
		function Ze() {
			I++, ue++, de++, fe++, r.value = !1, i.value = !1, ge.value = !1, he = {}, a.value = "list", _.value = "", g.value = "", v.value = null, U(!1), c.value = null, l.value = [], u.value = [], d.value = [], f.value = [], p.value = [], m.value = null, h.value = !1, E.value = null, ne.value = null, D.value = [], Je(), se.value = [], le.value = [], P.value = "move", ae.value = null, oe.value = [], O.value = [], k.value = [], A.value = null, j.value = null, M.value = !1, re.value = [], N.clear(), pe = !1, me = !1, H("", "");
		}
		function Qe(e) {
			n.value = !!e.detail?.authenticated, Ze(), n.value && Oe();
		}
		function $e(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function et(e) {
			let t = e.detail;
			if (!n.value || s.value || !L.value) {
				t?.reject?.();
				return;
			}
			De(L.value, [...l.value]).then((e) => e ? t?.resolve?.() : t?.reject?.());
		}
		function tt(e) {
			let t = e.detail?.resource;
			t && L.value?.id === t.folder_id && we(!1);
		}
		return Nn(() => {
			window.addEventListener("gfs:session", Qe), window.addEventListener("gfs:locale", $e), window.addEventListener("gfs:library-refresh", et), window.addEventListener("gfs:library-resource-restored", tt), document.getElementById("app-view")?.hidden === !1 && (n.value = !0, Oe());
		}), Pn(() => {
			Ze(), window.removeEventListener("gfs:session", Qe), window.removeEventListener("gfs:locale", $e), window.removeEventListener("gfs:library-refresh", et), window.removeEventListener("gfs:library-resource-restored", tt);
		}), (e, n) => (Y(), X("section", Ml, [
			Z("header", Nl, [Z("div", null, [
				Z("p", Pl, R(z.value.sequence), 1),
				Z("h2", Fl, R(z.value.title), 1),
				Z("p", null, R(z.value.description), 1)
			]), Z("button", {
				id: "refresh-button",
				class: "button button-quiet",
				type: "button",
				disabled: r.value || s.value || !L.value,
				onClick: n[0] ||= (e) => L.value && De(L.value, [...l.value])
			}, R(z.value.refresh), 9, Il)]),
			b.value ? (Y(), X("p", {
				key: 0,
				class: ce(["status-line", { error: y.value === "error" || y.value === "uncertain" }]),
				role: y.value === "error" ? "alert" : "status"
			}, R(b.value), 11, Ll)) : Q("", !0),
			r.value && !L.value ? (Y(), X("p", Rl, R(z.value.loading), 1)) : L.value ? (Y(), X(J, { key: 2 }, [
				Z("div", zl, [Z("nav", {
					class: "library-trail",
					"aria-label": z.value.folders
				}, [Z("button", {
					type: "button",
					disabled: s.value,
					onClick: n[1] ||= (e) => Ae(-1)
				}, R(z.value.root), 9, Vl), (Y(!0), X(J, null, q(l.value, (e, t) => (Y(), X("button", {
					key: e.id,
					type: "button",
					disabled: s.value,
					onClick: (e) => Ae(t)
				}, R(e.name), 9, Hl))), 128))], 8, Bl), Z("button", {
					class: "button button-secondary",
					type: "button",
					disabled: s.value,
					onClick: Be
				}, R(z.value.shareFolder), 9, Ul)]),
				Z("div", Wl, [
					Z("section", null, [
						Z("h3", null, R(z.value.folders), 1),
						u.value.length ? Q("", !0) : (Y(), X("p", Gl, R(z.value.emptyFolders), 1)),
						Z("div", Kl, [(Y(!0), X(J, null, q(u.value, (e) => (Y(), X("button", {
							key: e.id,
							type: "button",
							disabled: s.value,
							onClick: (t) => ke(e)
						}, [n[23] ||= Z("span", { "aria-hidden": "true" }, "/", -1), Z("strong", null, R(e.name), 1)], 8, ql))), 128))])
					]),
					Z("form", {
						class: "compact-form",
						onSubmit: xa(je, ["prevent"])
					}, [
						Z("strong", null, R(z.value.createFolder), 1),
						Z("label", null, [Z("span", null, R(z.value.folderName), 1), K(Z("input", {
							"onUpdate:modelValue": n[2] ||= (e) => x.value = e,
							required: "",
							maxlength: "255"
						}, null, 512), [[$, x.value]])]),
						Z("button", {
							class: "button button-secondary",
							type: "submit",
							disabled: s.value || zt(pe)
						}, R(z.value.createFolder), 9, Jl)
					], 32),
					L.value.parent_id === null ? Q("", !0) : (Y(), X("form", {
						key: 0,
						class: "compact-form folder-edit-form",
						onSubmit: xa(Me, ["prevent"])
					}, [
						Z("strong", null, R(z.value.renameMove), 1),
						Z("label", null, [Z("span", null, R(z.value.folderName), 1), K(Z("input", {
							"onUpdate:modelValue": n[3] ||= (e) => S.value = e,
							required: "",
							maxlength: "255"
						}, null, 512), [[$, S.value]])]),
						Z("label", null, [Z("span", null, R(z.value.parent), 1), K(Z("select", { "onUpdate:modelValue": n[4] ||= (e) => C.value = e }, [(Y(!0), X(J, null, q(d.value.filter((e) => e.id !== L.value?.id), (e) => (Y(), X("option", {
							key: e.id,
							value: e.id
						}, R(e.name ?? z.value.root), 9, Yl))), 128))], 512), [[
							ma,
							C.value,
							void 0,
							{ number: !0 }
						]])]),
						Z("button", {
							class: "button button-secondary",
							type: "submit",
							disabled: s.value || C.value === null || k.value.includes(L.value.id)
						}, R(z.value.saveFolder), 9, Xl)
					], 32))
				]),
				Z("form", {
					class: "library-filters",
					onSubmit: n[8] ||= xa((e) => !s.value && !r.value && !i.value && we(!1), ["prevent"])
				}, [
					Z("label", null, [Z("span", null, R(z.value.search), 1), K(Z("input", {
						"onUpdate:modelValue": n[5] ||= (e) => g.value = e,
						maxlength: "255"
					}, null, 512), [[$, g.value]])]),
					Z("label", null, [Z("span", null, R(z.value.type), 1), K(Z("select", {
						"onUpdate:modelValue": n[6] ||= (e) => _.value = e,
						disabled: a.value === "gallery" || i.value
					}, [
						Z("option", Ql, R(z.value.allTypes), 1),
						Z("option", $l, R(z.value.image), 1),
						Z("option", eu, R(z.value.file), 1),
						Z("option", tu, R(z.value.text), 1)
					], 8, Zl), [[ma, _.value]])]),
					Z("label", null, [Z("span", null, R(z.value.tag), 1), K(Z("select", { "onUpdate:modelValue": n[7] ||= (e) => v.value = e }, [Z("option", nu, R(z.value.allTags), 1), (Y(!0), X(J, null, q(f.value, (e) => (Y(), X("option", {
						key: e.id,
						value: e.id
					}, R(e.name), 9, ru))), 128))], 512), [[ma, v.value]])]),
					Z("div", null, [Z("button", {
						class: "button button-secondary",
						type: "submit",
						disabled: r.value || i.value || s.value
					}, R(z.value.apply), 9, iu), Z("button", {
						class: "button button-quiet",
						type: "button",
						disabled: r.value || i.value || s.value,
						onClick: Ee
					}, R(z.value.clear), 9, au)])
				], 32),
				Z("section", ou, [
					Z("h3", su, R(z.value.tagManager), 1),
					Z("form", { onSubmit: xa(Ne, ["prevent"]) }, [K(Z("input", {
						"onUpdate:modelValue": n[9] ||= (e) => w.value = e,
						required: "",
						maxlength: "255",
						"aria-label": z.value.tag
					}, null, 8, cu), [[$, w.value]]), Z("button", {
						class: "button button-secondary",
						type: "submit",
						disabled: s.value || zt(me)
					}, R(z.value.createTag), 9, lu)], 32),
					f.value.length ? Q("", !0) : (Y(), X("p", uu, R(z.value.noTags), 1)),
					Z("ul", null, [(Y(!0), X(J, null, q(f.value, (e) => (Y(), X("li", { key: e.id }, [ee.value === e.id ? (Y(), X(J, { key: 0 }, [
						K(Z("input", {
							"onUpdate:modelValue": n[10] ||= (e) => T.value = e,
							maxlength: "255",
							"aria-label": `${z.value.rename}: ${e.name}`
						}, null, 8, du), [[$, T.value]]),
						Z("button", {
							class: "button button-secondary",
							type: "button",
							disabled: s.value,
							onClick: (t) => Fe(e)
						}, R(z.value.save), 9, fu),
						Z("button", {
							class: "button button-quiet",
							type: "button",
							onClick: n[11] ||= (e) => ee.value = null
						}, R(z.value.cancel), 1)
					], 64)) : (Y(), X(J, { key: 1 }, [
						Z("span", null, R(e.name), 1),
						Z("button", {
							class: "button button-quiet",
							type: "button",
							disabled: s.value || O.value.includes(e.id),
							onClick: (t) => Pe(e)
						}, R(z.value.rename), 9, pu),
						Z("button", {
							class: "button button-danger",
							type: "button",
							disabled: s.value || O.value.includes(e.id),
							onClick: (t) => Ie(e)
						}, R(te.value === e.id ? z.value.confirmRemove : z.value.remove), 9, mu)
					], 64))]))), 128))])
				]),
				Z("section", hu, [
					Z("h3", gu, R(z.value.resources), 1),
					Z("div", {
						class: "resource-views",
						role: "group",
						"aria-label": z.value.view
					}, [(Y(), X(J, null, q(o, (e) => Z("button", {
						key: e,
						class: "button button-quiet",
						type: "button",
						"aria-pressed": a.value === e,
						disabled: r.value || i.value || s.value,
						onClick: (t) => Te(e)
					}, R(z.value[e]), 9, vu)), 64))], 8, _u),
					a.value === "gallery" ? (Y(), X("p", yu, R(z.value.galleryHint), 1)) : Q("", !0),
					Z("div", bu, [
						Z("button", {
							class: "button button-quiet",
							type: "button",
							disabled: s.value || i.value || r.value,
							onClick: n[12] ||= (e) => {
								ie.value = p.value.map((e) => e.id), F.value = !1;
							}
						}, R(z.value.selectLoaded), 9, xu),
						Z("button", {
							class: "button button-quiet",
							type: "button",
							disabled: s.value,
							onClick: Je
						}, R(z.value.clearSelection), 9, Su),
						Z("span", Cu, R(ye(z.value.selected, { count: ie.value.length })), 1)
					]),
					ie.value.length ? (Y(), X("form", {
						key: 1,
						class: "resource-batch",
						onSubmit: xa(Xe, ["prevent"])
					}, [
						Z("label", null, [Z("span", null, R(z.value.batch), 1), K(Z("select", {
							"onUpdate:modelValue": n[13] ||= (e) => P.value = e,
							disabled: s.value,
							onChange: n[14] ||= (e) => F.value = !1
						}, [(Y(), X(J, null, q([
							"move",
							"add_tags",
							"remove_tags",
							"recycle"
						], (e) => Z("option", {
							key: e,
							value: e
						}, R(z.value[e]), 9, Tu)), 64))], 40, wu), [[ma, P.value]])]),
						P.value === "move" ? (Y(), X("label", Eu, [Z("span", null, R(z.value.destination), 1), K(Z("select", {
							"onUpdate:modelValue": n[15] ||= (e) => ae.value = e,
							disabled: s.value
						}, [n[24] ||= Z("option", { value: null }, "—", -1), (Y(!0), X(J, null, q(d.value, (e) => (Y(), X("option", {
							key: e.id,
							value: e.id
						}, R(e.name ?? z.value.root), 9, Ou))), 128))], 8, Du), [[ma, ae.value]])])) : Q("", !0),
						P.value === "add_tags" || P.value === "remove_tags" ? (Y(), X("fieldset", ku, [Z("legend", null, R(z.value.selectedTags), 1), (Y(!0), X(J, null, q(f.value, (e) => (Y(), X("label", { key: e.id }, [K(Z("input", {
							"onUpdate:modelValue": n[16] ||= (e) => oe.value = e,
							type: "checkbox",
							value: e.id,
							disabled: s.value
						}, null, 8, Au), [[fa, oe.value]]), Yr(" " + R(e.name), 1)]))), 128))])) : Q("", !0),
						F.value ? (Y(), X("div", ju, [Z("p", null, R(ye(z.value.batchConfirm, { count: _e.value.length })), 1), Z("ul", null, [(Y(!0), X(J, null, q(_e.value, (e) => (Y(), X("li", { key: e.id }, R(e.name) + " (#" + R(e.id) + ")", 1))), 128))])])) : Q("", !0),
						Z("button", {
							class: ce(["button", P.value === "recycle" ? "button-danger" : "button-secondary"]),
							type: "submit",
							disabled: s.value || r.value || i.value || !ve.value
						}, R(F.value ? z.value.confirmRecycle : z.value.runBatch), 11, Mu),
						F.value ? (Y(), X("button", {
							key: 3,
							class: "button button-quiet",
							type: "button",
							onClick: n[17] ||= (e) => F.value = !1
						}, R(z.value.cancel), 1)) : Q("", !0)
					], 32)) : Q("", !0),
					se.value.length ? (Y(), X("ul", Nu, [(Y(!0), X(J, null, q(se.value, (e) => (Y(), X("li", {
						key: e.id,
						"data-state": e.state
					}, [Yr(R(e.name) + " (#" + R(e.id) + "): " + R(e.state === "failed" ? z.value.failedItem : e.state === "uncertain" ? z.value.uncertainItem : z.value[e.state]) + " ", 1), e.code ? (Y(), X("code", Fu, R(e.code), 1)) : Q("", !0)], 8, Pu))), 128))])) : Q("", !0),
					i.value ? (Y(), X("p", Iu, R(z.value.loading), 1)) : p.value.length ? Q("", !0) : (Y(), X("p", Lu, R(z.value.emptyResources), 1)),
					p.value.length ? (Y(), X("ul", {
						key: 5,
						id: "resource-list",
						class: ce(["library-list", `library-${a.value}`]),
						"aria-live": "polite"
					}, [(Y(!0), X(J, null, q(p.value, (e) => (Y(), X("li", { key: e.id }, [Z("label", Ru, [Z("input", {
						type: "checkbox",
						checked: ie.value.includes(e.id),
						disabled: s.value || r.value || i.value,
						onChange: (t) => Ye(e.id, t.target.checked)
					}, null, 40, zu), Yr(R(z.value.select) + " #" + R(e.id), 1)]), E.value === e.id && N.get(e.id) ? (Y(), X("form", {
						key: 0,
						class: "resource-editor",
						onSubmit: xa((t) => Ke(e), ["prevent"])
					}, [
						Z("label", null, [Z("span", null, R(z.value.name), 1), K(Z("input", {
							"onUpdate:modelValue": (t) => N.get(e.id).name = t,
							required: "",
							maxlength: "1024"
						}, null, 8, Vu), [[$, N.get(e.id).name]])]),
						Z("label", null, [Z("span", null, R(z.value.resourceTitle), 1), K(Z("input", {
							"onUpdate:modelValue": (t) => N.get(e.id).title = t,
							maxlength: "255"
						}, null, 8, Hu), [[$, N.get(e.id).title]])]),
						Z("label", Uu, [Z("span", null, R(z.value.resourceDescription), 1), K(Z("textarea", {
							"onUpdate:modelValue": (t) => N.get(e.id).description = t,
							maxlength: "4096",
							rows: "3"
						}, null, 8, Wu), [[$, N.get(e.id).description]])]),
						Z("label", null, [Z("span", null, R(z.value.destination), 1), K(Z("select", { "onUpdate:modelValue": (t) => N.get(e.id).folder_id = t }, [(Y(!0), X(J, null, q(d.value, (e) => (Y(), X("option", {
							key: e.id,
							value: e.id
						}, R(e.name ?? z.value.root), 9, Ku))), 128))], 8, Gu), [[
							ma,
							N.get(e.id).folder_id,
							void 0,
							{ number: !0 }
						]])]),
						Z("fieldset", qu, [Z("legend", null, R(z.value.selectedTags), 1), (Y(!0), X(J, null, q(f.value, (t) => (Y(), X("label", { key: t.id }, [K(Z("input", {
							"onUpdate:modelValue": (t) => N.get(e.id).tag_ids = t,
							type: "checkbox",
							value: t.id
						}, null, 8, Ju), [[fa, N.get(e.id).tag_ids]]), Yr(" " + R(t.name), 1)]))), 128))]),
						Z("div", Yu, [Z("button", {
							class: "button button-secondary",
							type: "submit",
							disabled: s.value
						}, R(z.value.save), 9, Xu), Z("button", {
							class: "button button-quiet",
							type: "button",
							onClick: (t) => {
								E.value = null, N.delete(e.id);
							}
						}, R(z.value.cancel), 9, Zu)])
					], 40, Bu)) : (Y(), X(J, { key: 1 }, [
						a.value === "gallery" && ge.value ? (Y(), Br(io, {
							key: `${zt(I)}-${e.id}`,
							src: `/api/v1/resources/${e.id}/preview`,
							name: e.name,
							unavailable: z.value.previewFailed
						}, null, 8, [
							"src",
							"name",
							"unavailable"
						])) : Q("", !0),
						Z("div", Qu, [
							Z("strong", null, R(e.name), 1),
							e.title ? (Y(), X("span", $u, R(e.title), 1)) : Q("", !0),
							Z("code", null, R(ye(z.value.id, { id: e.id })), 1)
						]),
						Z("div", ed, [
							Z("span", null, R(B(e.size_bytes)), 1),
							Z("span", null, R(new Date(e.updated_at).toLocaleString(t.value)), 1),
							Z("span", null, R(e.tag_ids.map((e) => f.value.find((t) => t.id === e)?.name).filter(Boolean).join(", ")), 1)
						]),
						Z("div", td, [
							Z("a", {
								class: "button button-secondary",
								href: Re(e.id),
								download: e.name
							}, R(z.value.download), 9, nd),
							Z("button", {
								class: "button button-secondary",
								type: "button",
								onClick: (t) => ze(e)
							}, R(z.value.shares), 9, rd),
							Z("button", {
								class: "button button-quiet",
								type: "button",
								disabled: s.value || D.value.includes(e.id),
								onClick: (t) => Le(e)
							}, R(z.value.edit), 9, id),
							Z("button", {
								class: "button button-danger",
								type: "button",
								disabled: s.value || D.value.includes(e.id),
								onClick: (t) => qe(e)
							}, R(ne.value === e.id ? z.value.confirmRecycle : z.value.recycle), 9, ad)
						])
					], 64))]))), 128))], 2)) : Q("", !0),
					h.value ? (Y(), X("button", {
						key: 6,
						id: "load-more-button",
						class: "button button-secondary library-more",
						type: "button",
						disabled: r.value || i.value || s.value,
						onClick: n[18] ||= (e) => we(!0)
					}, R(z.value.loadMore), 9, od)) : Q("", !0)
				]),
				p.value.length ? (Y(), X("section", sd, [
					Z("h3", cd, R(z.value.publicationTitle), 1),
					Z("div", ld, [(Y(!0), X(J, null, q(p.value, (e) => (Y(), X("button", {
						key: e.id,
						class: "button button-quiet",
						type: "button",
						"aria-pressed": A.value?.id === e.id,
						disabled: s.value,
						onClick: (t) => Ve(e)
					}, R(e.name), 9, ud))), 128))]),
					M.value ? (Y(), X("p", dd, R(z.value.publicationLoading), 1)) : A.value && j.value ? (Y(), X(J, { key: 1 }, [j.value.active_block ? (Y(), X("div", fd, [
						Z("strong", null, R(z.value.blocked), 1),
						Z("p", null, R(j.value.active_block.reason), 1),
						Z("time", { datetime: j.value.active_block.blocked_at }, R(new Date(j.value.active_block.blocked_at).toLocaleString(t.value)), 9, pd)
					])) : j.value.publication ? (Y(), X("div", md, [
						Z("div", null, [Z("strong", null, R(Ue(j.value.publication.state)), 1), Z("code", null, R(j.value.publication.public_id), 1)]),
						Z("dl", null, [
							Z("div", null, [Z("dt", null, R(z.value.publisher), 1), Z("dd", null, R(j.value.publication.publisher), 1)]),
							Z("div", null, [Z("dt", null, R(z.value.publishedAt), 1), Z("dd", null, R(new Date(j.value.publication.published_at).toLocaleString(t.value)), 1)]),
							Z("div", null, [Z("dt", null, R(z.value.views), 1), Z("dd", null, R(j.value.publication.view_count), 1)]),
							Z("div", null, [Z("dt", null, R(z.value.downloads), 1), Z("dd", null, R(j.value.publication.download_count), 1)])
						]),
						j.value.publication.state === "active" ? (Y(), X("div", hd, [Z("a", {
							class: "button button-secondary",
							href: `/r/${j.value.publication.public_id}`
						}, R(z.value.detailLink), 9, gd), Z("a", {
							class: "button button-secondary",
							href: We()
						}, R(z.value.rawLink), 9, _d)])) : Q("", !0),
						Z("div", vd, [
							j.value.publication.state === "active" ? (Y(), X("button", {
								key: 0,
								class: "button button-quiet",
								type: "button",
								disabled: s.value || re.value.includes(A.value.id),
								onClick: n[19] ||= (e) => Ge("unpublish")
							}, R(z.value.unpublish), 9, yd)) : Q("", !0),
							j.value.publication.state === "unpublished" ? (Y(), X("button", {
								key: 1,
								class: "button button-primary",
								type: "button",
								disabled: s.value || re.value.includes(A.value.id),
								onClick: n[20] ||= (e) => Ge("republish")
							}, R(z.value.republish), 9, bd)) : Q("", !0),
							j.value.publication.state === "hidden" ? Q("", !0) : (Y(), X("button", {
								key: 2,
								class: "button button-quiet",
								type: "button",
								disabled: s.value || re.value.includes(A.value.id),
								onClick: n[21] ||= (e) => Ge("rotate")
							}, R(z.value.rotate), 9, xd))
						])
					])) : (Y(), X("div", Sd, [Z("p", null, R(z.value.publicationNone), 1), Z("button", {
						class: "button button-primary",
						type: "button",
						disabled: s.value || re.value.includes(A.value.id),
						onClick: n[22] ||= (e) => Ge("publish")
					}, R(z.value.publish), 9, Cd)]))], 64)) : Q("", !0)
				])) : Q("", !0)
			], 64)) : Q("", !0)
		]));
	}
}), Td = {
	class: "recycle-panel",
	"aria-labelledby": "recycle-title"
}, Ed = { class: "recycle-heading" }, Dd = { class: "sequence" }, Od = { id: "recycle-title" }, kd = ["disabled"], Ad = ["role"], jd = {
	key: 1,
	class: "status-line",
	role: "status"
}, Md = {
	key: 2,
	class: "recycle-empty"
}, Nd = {
	key: 3,
	class: "recycle-list",
	"aria-live": "polite"
}, Pd = { class: "recycle-name" }, Fd = { class: "recycle-actions" }, Id = [
	"aria-label",
	"disabled",
	"onClick"
], Ld = [
	"aria-label",
	"disabled",
	"onClick"
], Rd = ["disabled"], zd = /* @__PURE__ */ Cn({
	__name: "RecyclePanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G([]), o = /* @__PURE__ */ G(!1), s = /* @__PURE__ */ G(null), c = /* @__PURE__ */ G(null), l = /* @__PURE__ */ G([]), u = /* @__PURE__ */ G(null), d = /* @__PURE__ */ G(null), f = /* @__PURE__ */ G(""), p = 0, m = !1, h = yi(() => t.value === "en" ? {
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
				let r = ls(await window.gfsRecycleAPI.list(u), "recycled");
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
				let i = cs(await window.gfsRecycleAPI.get(e.id), e.id);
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
					let t = cs(await window.gfsRecycleAPI.get(e.id), e.id, "active");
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
		return Nn(() => {
			window.addEventListener("gfs:session", T), window.addEventListener("gfs:locale", te), window.addEventListener("gfs:recycle-changed", E), document.getElementById("app-view")?.hidden === !1 && (n.value = !0, S());
		}), Pn(() => {
			ee(), window.removeEventListener("gfs:session", T), window.removeEventListener("gfs:locale", te), window.removeEventListener("gfs:recycle-changed", E);
		}), (e, t) => (Y(), X("section", Td, [
			Z("header", Ed, [Z("div", null, [
				Z("p", Dd, R(h.value.sequence), 1),
				Z("h2", Od, R(h.value.title), 1),
				Z("p", null, R(h.value.description), 1)
			]), Z("button", {
				class: "button button-quiet",
				type: "button",
				disabled: r.value || i.value,
				onClick: t[0] ||= (e) => S(!1)
			}, R(h.value.refresh), 9, kd)]),
			f.value ? (Y(), X("p", {
				key: 0,
				class: ce(["status-line", { error: f.value === "error" || f.value === "uncertain" || f.value === "conflict" }]),
				role: f.value === "error" ? "alert" : "status"
			}, R(h.value[f.value]), 11, Ad)) : Q("", !0),
			r.value && a.value.length === 0 ? (Y(), X("p", jd, R(h.value.loading), 1)) : !r.value && a.value.length === 0 ? (Y(), X("p", Md, R(h.value.empty), 1)) : (Y(), X("ul", Nd, [(Y(!0), X(J, null, q(a.value, (e) => (Y(), X("li", { key: e.id }, [
				Z("div", Pd, [Z("strong", null, R(e.name), 1), Z("code", null, R(g(h.value.id, { id: e.id })), 1)]),
				Z("dl", null, [Z("div", null, [Z("dt", null, R(h.value.size), 1), Z("dd", null, R(_(e.size_bytes)), 1)]), Z("div", null, [Z("dt", null, R(h.value.updated), 1), Z("dd", null, R(v(e.updated_at)), 1)])]),
				Z("div", Fd, [Z("button", {
					class: "button button-secondary",
					type: "button",
					"aria-label": `${h.value.restore}: ${e.name}`,
					disabled: i.value || r.value || l.value.includes(e.id),
					onClick: (t) => w(e, "restore")
				}, R(u.value === e.id && d.value === "restore" ? h.value.restoring : h.value.restore), 9, Id), Z("button", {
					class: "button button-danger",
					type: "button",
					"aria-label": `${c.value === e.id ? h.value.confirmPurge : h.value.purge}: ${e.name}`,
					disabled: i.value || r.value || l.value.includes(e.id),
					onClick: (t) => w(e, "purge")
				}, R(u.value === e.id && d.value === "purge" ? h.value.purging : c.value === e.id ? h.value.confirmPurge : h.value.purge), 9, Ld)])
			]))), 128))])),
			o.value ? (Y(), X("button", {
				key: 4,
				class: "button button-secondary recycle-more",
				type: "button",
				disabled: r.value || i.value,
				onClick: t[1] ||= (e) => S(!0)
			}, R(h.value.loadMore), 9, Rd)) : Q("", !0)
		]));
	}
}), Bd = /^gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/;
function Vd(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function Hd(e, t) {
	let n = Object.keys(e).sort();
	return n.length === t.length && n.every((e, n) => e === [...t].sort()[n]);
}
function Ud(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function Wd(e) {
	return Number.isSafeInteger(e) && Number(e) >= 0;
}
function Gd(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function Kd(e, t = !1) {
	return t && e === null || typeof e == "string" && e.length > 0;
}
function qd(e, t, n, r) {
	return typeof e == "string" && e === `${r}/s/${t}${n}`;
}
function Jd(e) {
	return /^\/s\/(gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048])$/.exec(e)?.[1] ?? null;
}
function Yd(e, t, n = location.origin) {
	if (!Bd.test(t)) throw Error("invalid share metadata response");
	let r = Vd(e), i = Vd(r?.share);
	if (!r || !Hd(r, ["share"]) || !i || !Hd(i, [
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
	]) || i.target_type !== "resource" && i.target_type !== "folder" || !Ud(i.target_id) || !Kd(i.name, i.target_type === "folder") || typeof i.sharer_display_name != "string" || i.sharer_display_name.length === 0 || !Gd(i.created_at) || !Gd(i.expires_at) || !Wd(i.page_views) || !Wd(i.consumed_downloads) || !(i.max_downloads === null || Ud(i.max_downloads)) || !(i.remaining_downloads === null || Wd(i.remaining_downloads)) || i.max_downloads === null != (i.remaining_downloads === null)) throw Error("invalid share metadata response");
	if (i.target_type === "resource") {
		if (!Wd(i.size_bytes) || i.type !== "file" && i.type !== "text" || !(i.thumbnail_url === null || qd(i.thumbnail_url, t, "/thumbnail", n)) || !qd(i.download_url, t, "/download", n)) throw Error("invalid share metadata response");
	} else if (i.size_bytes !== null || i.type !== null || i.thumbnail_url !== null || i.download_url !== null) throw Error("invalid share metadata response");
	return i;
}
function Xd(e, t) {
	let n = Vd(e);
	return n && Hd(n, ["folder_id", "name"]) && Ud(n.folder_id) && Kd(n.name, t) ? n : null;
}
function Zd(e, t, n = location.origin) {
	if (!Bd.test(t)) throw Error("invalid share entries response");
	let r = Vd(e), i = Xd(r?.current_folder, !0), a = r?.parent_folder === null ? null : Xd(r?.parent_folder, !0);
	if (!r || !Hd(r, [
		"current_folder",
		"parent_folder",
		"folders",
		"files",
		"has_more",
		"next_cursor"
	]) || !i || r.parent_folder !== null && !a || !Array.isArray(r.folders) || !Array.isArray(r.files) || typeof r.has_more != "boolean" || !(r.next_cursor === null || typeof r.next_cursor == "string" && r.next_cursor.length > 0 && r.next_cursor.length <= 4096) || r.has_more !== (typeof r.next_cursor == "string")) throw Error("invalid share entries response");
	let o = r.folders.map((e) => Xd(e, !1));
	if (o.some((e) => e === null)) throw Error("invalid share entries response");
	for (let e of r.files) {
		let r = Vd(e);
		if (!r || !Hd(r, [
			"resource_id",
			"name",
			"size_bytes",
			"type",
			"thumbnail_url",
			"download_url"
		]) || !Ud(r.resource_id) || !Kd(r.name) || !Wd(r.size_bytes) || r.type !== "file" && r.type !== "text" || !(r.thumbnail_url === null || qd(r.thumbnail_url, t, `/files/${r.resource_id}/thumbnail`, n)) || !qd(r.download_url, t, `/files/${r.resource_id}/download`, n)) throw Error("invalid share entries response");
	}
	return {
		...r,
		current_folder: i,
		parent_folder: a,
		folders: o,
		files: r.files
	};
}
function Qd(e, t) {
	let n = new URLSearchParams({ limit: "50" });
	return e !== null && n.set("folder_id", String(e)), t && n.set("cursor", t), n.toString().replaceAll("+", "%20");
}
function $d(e, t) {
	return typeof e == "string" && e.length > 0 && [...e].length <= t && e.trim() === e && !/\p{Cc}/u.test(e);
}
function ef(e) {
	let t = Vd(e);
	if (!t || !Hd(t, [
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
	]) || !Ud(t.id) || t.target_type !== "resource" && t.target_type !== "folder" || !Ud(t.target_id) || !$d(t.sharer_display_name, 191) || t.status !== "active" && t.status !== "expired" && t.status !== "revoked" || !Gd(t.expires_at) || !Gd(t.created_at) || Date.parse(t.created_at) >= Date.parse(t.expires_at) || !(t.revoked_at === null || Gd(t.revoked_at)) || t.status === "revoked" != (t.revoked_at !== null) || !(t.max_downloads === null || Ud(t.max_downloads)) || !Wd(t.consumed_downloads) || !(t.remaining_downloads === null || Wd(t.remaining_downloads)) || t.max_downloads === null != (t.remaining_downloads === null) || !Wd(t.page_views)) return null;
	let n = Date.parse(t.expires_at) <= Date.now();
	return t.status === "active" && n || t.status === "expired" && !n || t.max_downloads !== null && (Number(t.consumed_downloads) > Number(t.max_downloads) || Number(t.remaining_downloads) > Number(t.max_downloads) - Number(t.consumed_downloads) || (t.status === "expired" || t.status === "revoked") && t.remaining_downloads !== 0) ? null : t;
}
function tf(e, t = null) {
	let n = Vd(e);
	if (t !== null && !Ud(t) || !n || !Hd(n, [
		"shares",
		"has_more",
		"next_before_id"
	]) || !Array.isArray(n.shares) || typeof n.has_more != "boolean" || !(n.next_before_id === null || Ud(n.next_before_id)) || n.has_more !== (n.next_before_id !== null)) throw Error("invalid share management response");
	let r = n.shares.map(ef);
	if (r.some((e) => e === null) || r.some((e, n) => t !== null && Number(e?.id) >= t || n > 0 && Number(r[n - 1]?.id) <= Number(e?.id)) || n.has_more && (r.length === 0 || n.next_before_id !== r.at(-1)?.id)) throw Error("invalid share management response");
	return {
		shares: r,
		has_more: n.has_more,
		next_before_id: n.next_before_id
	};
}
function nf(e, t, n = location.origin) {
	let r = Vd(e), i = ef(r?.share);
	if (!Ud(t.target_id) || t.target_type !== "resource" && t.target_type !== "folder" || !r || !Hd(r, [
		"share",
		"detail_url",
		"download_url"
	]) || !i || i.target_type !== t.target_type || i.target_id !== t.target_id || i.status !== "active" || i.created_at >= i.expires_at || Date.parse(i.expires_at) !== Date.parse(t.expires_at) || i.max_downloads !== t.max_downloads || i.consumed_downloads !== 0 || i.page_views !== 0 || i.remaining_downloads !== t.max_downloads || typeof r.detail_url != "string") throw Error("invalid share creation response");
	let a = RegExp(`^${n.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}/s/(gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048])$`).exec(r.detail_url)?.[1];
	if (!a || t.target_type === "resource" && !qd(r.download_url, a, "/download", n) || t.target_type === "folder" && r.download_url !== null) throw Error("invalid share creation response");
	return r;
}
function rf(e, t) {
	let n = Vd(e);
	if (!Ud(t) || !n || !Hd(n, ["revoked_share_id"]) || n.revoked_share_id !== t) throw Error("invalid share revocation response");
	return t;
}
function af(e) {
	let t = Vd(e), n = [
		"can_login",
		"can_upload_web",
		"can_upload_api",
		"can_publish_public",
		"can_create_private_share",
		"can_share_folder",
		"can_create_api_token"
	];
	return t && Hd(t, n) && n.every((e) => typeof t[e] == "boolean") ? t : null;
}
function of(e) {
	let t = Vd(e), n = [
		"storage_quota_bytes",
		"max_file_size_bytes",
		"max_file_count",
		"monthly_egress_bytes",
		"download_bandwidth_bps",
		"max_share_lifetime_seconds",
		"max_share_downloads"
	];
	return t && Hd(t, n) && n.every((e) => Wd(t[e])) ? t : null;
}
function sf(e) {
	let t = Vd(e), n = Vd(t?.policy), r = Vd(n?.group), i = af(n?.capabilities), a = of(n?.numeric_limits), o = of(n?.system_hard_limits);
	if (!t || !Hd(t, ["policy"]) || !n || !Hd(n, [
		"user_id",
		"group",
		"override_policy_version",
		"capabilities",
		"numeric_limits",
		"system_hard_limits"
	]) || !Ud(n.user_id) || !Ud(n.override_policy_version) || !r || !Hd(r, [
		"id",
		"name",
		"system_key",
		"status",
		"policy_version"
	]) || !Ud(r.id) || typeof r.name != "string" || r.system_key !== null && r.system_key !== "default_admin" && r.system_key !== "default_user" || r.status !== "active" && r.status !== "disabled" || !Ud(r.policy_version) || !i || !a || !o || !Ud(a.max_share_lifetime_seconds) || o.max_share_lifetime_seconds !== 31536e3 || o.max_share_downloads !== 0 || a.max_share_lifetime_seconds > o.max_share_lifetime_seconds) throw Error("invalid Share policy response");
	return {
		can_create_private_share: i.can_create_private_share,
		can_share_folder: i.can_share_folder,
		max_share_lifetime_seconds: a.max_share_lifetime_seconds,
		max_share_downloads: a.max_share_downloads
	};
}
//#endregion
//#region src/ShareDetail.vue?vue&type=script&setup=true&lang.ts
var cf = { class: "share-page" }, lf = { class: "share-header" }, uf = {
	class: "share-content",
	"aria-labelledby": "share-title"
}, df = { class: "sequence" }, ff = {
	key: 0,
	id: "share-title",
	role: "status"
}, pf = {
	key: 1,
	id: "share-title"
}, mf = { class: "share-intro" }, hf = { id: "share-title" }, gf = ["src"], _f = { class: "share-facts" }, vf = { key: 0 }, yf = {
	key: 0,
	class: "share-actions"
}, bf = ["href", "aria-label"], xf = ["aria-label"], Sf = ["aria-label"], Cf = ["disabled"], wf = {
	key: 1,
	class: "status-line",
	role: "status"
}, Tf = {
	key: 2,
	class: "status-line error",
	role: "alert"
}, Ef = {
	key: 3,
	class: "share-empty"
}, Df = {
	key: 4,
	class: "share-entries"
}, Of = ["disabled", "onClick"], kf = ["src"], Af = { class: "share-file-actions" }, jf = ["href", "aria-label"], Mf = ["aria-label", "onClick"], Nf = {
	key: 5,
	class: "status-line error",
	role: "alert"
}, Pf = ["disabled"], Ff = /* @__PURE__ */ Cn({
	__name: "ShareDetail",
	setup(e) {
		let t = Jd(location.pathname) ?? "", n = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), r = /* @__PURE__ */ G(null), i = /* @__PURE__ */ G(null), a = /* @__PURE__ */ G(!0), o = /* @__PURE__ */ G(!1), s = /* @__PURE__ */ G(!1), c = /* @__PURE__ */ G(!1), l = /* @__PURE__ */ G(""), u = null, d = yi(() => n.value === "en" ? {
			private: "Private share",
			eyebrow: "Restricted access",
			loading: "Loading share...",
			unavailable: "This share is not available.",
			sharedBy: "Shared by",
			created: "Created",
			expires: "Expires",
			size: "Size",
			views: "Page views",
			downloads: "Downloads",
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
			sharedBy: "分享者",
			created: "创建时间",
			expires: "过期时间",
			size: "大小",
			views: "页面访问",
			downloads: "下载次数",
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
		}), f = yi(() => (i.value?.folders.length ?? 0) + (i.value?.files.length ?? 0));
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
			o.value = !0, c.value = !1;
			try {
				let r = n ? i.value?.next_cursor ?? null : null, a = await fetch(`/s/${t}/entries?${Qd(e, r)}`, {
					credentials: "omit",
					headers: { Accept: "application/json" }
				});
				if (!a.ok) throw Error("entries request failed");
				let o = Zd(await a.json(), t);
				u = e, i.value = n && i.value ? {
					...o,
					folders: i.value.folders.concat(o.folders),
					files: i.value.files.concat(o.files)
				} : o;
			} catch {
				c.value = !0;
			} finally {
				o.value = !1;
			}
		}
		async function g(e) {
			try {
				let t = !1;
				if (navigator.clipboard) try {
					await navigator.clipboard.writeText(e), t = !0;
				} catch {
					t = !1;
				}
				if (!t) {
					let t = document.createElement("textarea");
					t.value = e, t.setAttribute("readonly", ""), t.className = "share-copy-field", document.body.appendChild(t), t.select();
					let n = document.execCommand("copy");
					if (t.remove(), !n) throw Error("copy failed");
				}
				l.value = e, window.setTimeout(() => {
					l.value === e && (l.value = "");
				}, 1400);
			} catch {
				l.value = "";
			}
		}
		async function _() {
			try {
				let e = await fetch(`/s/${t}/metadata`, {
					credentials: "omit",
					headers: { Accept: "application/json" }
				});
				if (!e.ok) throw Error("metadata request failed");
				r.value = Yd(await e.json(), t), r.value.target_type === "folder" && await h(null);
			} catch {
				s.value = !0, r.value = null;
			} finally {
				a.value = !1;
			}
		}
		function v(e) {
			return e.thumbnail_url ?? "";
		}
		return Nn(() => {
			window.addEventListener("gfs:locale", p), _();
		}), Pn(() => window.removeEventListener("gfs:locale", p)), (e, t) => (Y(), X("main", cf, [Z("header", lf, [t[3] ||= Z("a", {
			class: "share-wordmark",
			href: "/",
			"aria-label": "GFS"
		}, "GFS", -1), Z("span", null, R(d.value.private), 1)]), Z("section", uf, [Z("p", df, R(d.value.eyebrow), 1), a.value ? (Y(), X("h1", ff, R(d.value.loading), 1)) : s.value || !r.value ? (Y(), X("h1", pf, R(d.value.unavailable), 1)) : (Y(), X(J, { key: 2 }, [
			Z("div", mf, [Z("div", null, [Z("h1", hf, R(r.value.name || d.value.browse), 1), Z("p", null, [Yr(R(d.value.sharedBy) + " ", 1), Z("strong", null, R(r.value.sharer_display_name), 1)])]), r.value.thumbnail_url ? (Y(), X("img", {
				key: 0,
				class: "share-preview",
				src: r.value.thumbnail_url,
				alt: ""
			}, null, 8, gf)) : Q("", !0)]),
			Z("dl", _f, [
				Z("div", null, [Z("dt", null, R(d.value.created), 1), Z("dd", null, R(m(r.value.created_at)), 1)]),
				Z("div", null, [Z("dt", null, R(d.value.expires), 1), Z("dd", null, R(m(r.value.expires_at)), 1)]),
				r.value.size_bytes === null ? Q("", !0) : (Y(), X("div", vf, [Z("dt", null, R(d.value.size), 1), Z("dd", null, R(zt(eo)(r.value.size_bytes, n.value)), 1)])),
				Z("div", null, [Z("dt", null, R(d.value.views), 1), Z("dd", null, R(r.value.page_views), 1)]),
				Z("div", null, [Z("dt", null, R(d.value.downloads), 1), Z("dd", null, R(r.value.consumed_downloads), 1)]),
				Z("div", null, [Z("dt", null, R(d.value.remaining), 1), Z("dd", null, R(r.value.remaining_downloads === null ? d.value.unlimited : r.value.remaining_downloads), 1)])
			]),
			r.value.download_url ? (Y(), X("div", yf, [Z("a", {
				class: "button button-primary",
				href: r.value.download_url,
				"aria-label": `${d.value.download}: ${r.value.name}`
			}, R(d.value.download), 9, bf), Z("button", {
				class: "button button-secondary",
				type: "button",
				"aria-label": `${d.value.copy}: ${r.value.name}`,
				onClick: t[0] ||= (e) => g(r.value.download_url)
			}, R(l.value === r.value.download_url ? d.value.copied : d.value.copy), 9, xf)])) : Q("", !0),
			r.value.target_type === "folder" ? (Y(), X("section", {
				key: 1,
				class: "share-browser",
				"aria-label": d.value.browse
			}, [
				i.value?.parent_folder ? (Y(), X("button", {
					key: 0,
					class: "button button-quiet share-parent",
					type: "button",
					disabled: o.value,
					onClick: t[1] ||= (e) => h(i.value.parent_folder.folder_id)
				}, R(d.value.parent), 9, Cf)) : Q("", !0),
				o.value && !i.value ? (Y(), X("p", wf, R(d.value.loading), 1)) : c.value && !i.value ? (Y(), X("p", Tf, R(d.value.unavailable), 1)) : i.value && f.value === 0 ? (Y(), X("p", Ef, R(d.value.empty), 1)) : i.value ? (Y(), X("ul", Df, [(Y(!0), X(J, null, q(i.value.folders, (e) => (Y(), X("li", { key: `folder-${e.folder_id}` }, [Z("button", {
					class: "share-folder",
					type: "button",
					disabled: o.value,
					onClick: (t) => h(e.folder_id)
				}, [
					Z("span", null, R(d.value.folder), 1),
					Z("strong", null, R(e.name), 1),
					t[4] ||= Z("span", { "aria-hidden": "true" }, "→", -1)
				], 8, Of)]))), 128)), (Y(!0), X(J, null, q(i.value.files, (e) => (Y(), X("li", {
					key: `file-${e.resource_id}`,
					class: ce(["share-file", { "without-thumbnail": !v(e) }])
				}, [
					v(e) ? (Y(), X("img", {
						key: 0,
						src: v(e),
						alt: ""
					}, null, 8, kf)) : Q("", !0),
					Z("div", null, [
						Z("span", null, R(d.value.file), 1),
						Z("strong", null, R(e.name), 1),
						Z("small", null, R(zt(eo)(e.size_bytes, n.value)), 1)
					]),
					Z("div", Af, [Z("a", {
						class: "button button-primary",
						href: e.download_url,
						"aria-label": `${d.value.download}: ${e.name}`
					}, R(d.value.download), 9, jf), Z("button", {
						class: "button button-secondary",
						type: "button",
						"aria-label": `${d.value.copy}: ${e.name}`,
						onClick: (t) => g(e.download_url)
					}, R(l.value === e.download_url ? d.value.copied : d.value.copy), 9, Mf)])
				], 2))), 128))])) : Q("", !0),
				c.value && i.value ? (Y(), X("p", Nf, R(d.value.unavailable), 1)) : Q("", !0),
				i.value?.next_cursor ? (Y(), X("button", {
					key: 6,
					class: "button button-secondary share-more",
					type: "button",
					disabled: o.value,
					onClick: t[2] ||= (e) => h(zt(u), !0)
				}, R(d.value.more), 9, Pf)) : Q("", !0)
			], 8, Sf)) : Q("", !0)
		], 64))])]));
	}
}), If = { class: "share-manager-header" }, Lf = { class: "sequence" }, Rf = { id: "share-manager-title" }, zf = {
	key: 0,
	class: "share-manager-target"
}, Bf = { class: "share-manager-header-actions" }, Vf = ["aria-label"], Hf = ["aria-pressed"], Uf = ["aria-pressed"], Wf = ["aria-label", "disabled"], Gf = {
	class: "share-manager-create",
	"aria-labelledby": "share-create-title"
}, Kf = { id: "share-create-title" }, qf = {
	key: 0,
	class: "status-line error",
	role: "status"
}, Jf = {
	key: 1,
	class: "status-line error",
	role: "status"
}, Yf = ["max"], Xf = ["disabled"], Zf = ["role"], Qf = { class: "one-time-label" }, $f = { key: 0 }, ep = {
	class: "share-manager-index",
	"aria-labelledby": "share-index-title"
}, tp = { class: "share-manager-index-heading" }, np = { id: "share-index-title" }, rp = ["disabled"], ip = {
	key: 0,
	class: "status-line",
	role: "status"
}, ap = {
	key: 1,
	class: "share-manager-empty"
}, op = {
	key: 2,
	class: "share-manager-list",
	"aria-live": "polite"
}, sp = { class: "share-manager-identity" }, cp = ["data-state"], lp = ["disabled", "onClick"], up = ["disabled"], dp = /* @__PURE__ */ Cn({
	__name: "SharePanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(null), i = /* @__PURE__ */ G(null), a = /* @__PURE__ */ G(null), o = /* @__PURE__ */ G([]), s = /* @__PURE__ */ G(!1), c = /* @__PURE__ */ G(!1), l = /* @__PURE__ */ G(!1), u = /* @__PURE__ */ G(!1), d = /* @__PURE__ */ G(null), f = /* @__PURE__ */ G(""), p = /* @__PURE__ */ G(""), m = /* @__PURE__ */ G(null), h = /* @__PURE__ */ G(""), g = /* @__PURE__ */ G(null), _ = /* @__PURE__ */ G([]), v = /* @__PURE__ */ G(!1), y = /* @__PURE__ */ G(""), b = /* @__PURE__ */ G(""), x = /* @__PURE__ */ G(null), S = 0, C = yi(() => t.value === "en" ? {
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
				let t = sf(await window.gfsShareAPI.policy());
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
				let a = tf(await window.gfsShareAPI.list(r), r);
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
			if (l.value || c.value || v.value || !a.value?.can_create_private_share || i.value?.targetType === "folder" && !a.value.can_share_folder) return;
			let e = j();
			if (!e) return;
			let t = S;
			l.value = !0, te(), E("", "");
			try {
				let r = nf(await window.gfsShareAPI.create(e), e);
				if (!n.value || t !== S || i.value?.targetID !== e.target_id || i.value.targetType !== e.target_type) return;
				m.value = r, o.value = [r.share, ...o.value.filter((e) => e.id !== r.share.id)], T(), E("success", C.value.createdOK), await nn(), x.value?.focus();
			} catch (e) {
				if (!n.value || t !== S) return;
				O(e) ? (v.value = !0, E("uncertain", C.value.uncertainCreate)) : E("error", C.value.failed);
			} finally {
				t === S && (l.value = !1);
			}
		}
		async function re(e, t) {
			let r = null;
			for (; n.value && t === S;) {
				let t = tf(await window.gfsShareAPI.list(r), r), n = t.shares.find((t) => t.id === e);
				if (n) return n;
				if (!t.has_more || t.shares.at(-1).id < e) return null;
				r = t.next_before_id;
			}
			return null;
		}
		async function N(e) {
			if (e.status === "revoked" || l.value || _.value.includes(e.id)) return;
			if (g.value !== e.id) {
				g.value = e.id;
				return;
			}
			let t = S;
			l.value = !0, E("", "");
			try {
				if (rf(await window.gfsShareAPI.revoke(e.id), e.id), !n.value || t !== S) return;
				g.value = null, await A(!1), E("success", C.value.revokedOK);
			} catch (r) {
				if (!n.value || t !== S) return;
				if (O(r)) {
					try {
						if ((await re(e.id, t))?.status === "revoked") {
							await A(!1), g.value = null, E("success", C.value.revokedOK);
							return;
						}
					} catch {}
					_.value = [.../* @__PURE__ */ new Set([..._.value, e.id])], E("uncertain", C.value.uncertainRevoke);
				} else E("error", C.value.failed);
			} finally {
				t === S && (l.value = !1);
			}
		}
		async function ie(e, t) {
			let n = !1;
			if (navigator.clipboard) try {
				await navigator.clipboard.writeText(e), n = !0;
			} catch {
				n = !1;
			}
			if (!n) {
				let t = document.createElement("textarea");
				t.value = e, t.className = "share-copy-field", t.setAttribute("readonly", ""), document.body.append(t);
				try {
					t.select(), n = document.execCommand("copy");
				} finally {
					t.remove();
				}
			}
			h.value = n ? t : "";
		}
		function P(e) {
			return e === "active" ? C.value.active : e === "expired" ? C.value.expired : C.value.revoked;
		}
		function ae(e) {
			return new Date(e).toLocaleString(t.value);
		}
		function oe(e) {
			return `${e.target_type === "resource" ? C.value.resource : C.value.folder} #${e.target_id}`;
		}
		function F(e = !1) {
			S++, s.value = !1, c.value = !1, l.value = !1, i.value = null, a.value = null, o.value = [], u.value = !1, d.value = null, g.value = null, _.value = [], v.value = !1, te(), E("", ""), e && r.value?.open && r.value.close();
		}
		function se() {
			l.value || (r.value?.close(), F());
		}
		function le() {
			r.value?.open || F();
		}
		function I(e) {
			n.value = !!e.detail?.authenticated, n.value || F(!0);
		}
		function ue(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function de(e) {
			window.dispatchEvent(new CustomEvent("gfs:locale-request", { detail: { locale: e } }));
		}
		function fe() {
			te();
		}
		function pe(e) {
			let t = e.detail;
			if (!n.value || !t || t.targetType !== "resource" && t.targetType !== "folder" || !Number.isSafeInteger(t.targetID) || t.targetID <= 0 || !(t.name === null || typeof t.name == "string" && t.name.length > 0)) return;
			F(), i.value = {
				targetType: t.targetType,
				targetID: t.targetID,
				name: t.name
			}, T();
			let a = S;
			r.value?.showModal(), k(a), A(!1);
		}
		return Nn(() => {
			window.addEventListener("gfs:session", I), window.addEventListener("gfs:locale", ue), window.addEventListener("gfs:share-open", pe), window.addEventListener("pagehide", fe), window.addEventListener("pageshow", fe), n.value = document.getElementById("app-view")?.hidden === !1;
		}), Pn(() => {
			F(!0), window.removeEventListener("gfs:session", I), window.removeEventListener("gfs:locale", ue), window.removeEventListener("gfs:share-open", pe), window.removeEventListener("pagehide", fe), window.removeEventListener("pageshow", fe);
		}), (e, n) => (Y(), X("dialog", {
			ref_key: "dialog",
			ref: r,
			class: "share-manager-dialog",
			"aria-labelledby": "share-manager-title",
			onClose: le,
			onCancel: n[8] ||= (e) => l.value && e.preventDefault()
		}, [
			Z("header", If, [Z("div", null, [
				Z("p", Lf, R(C.value.sequence), 1),
				Z("h2", Rf, R(C.value.title), 1),
				i.value ? (Y(), X("p", zf, [Z("strong", null, R(i.value.targetType === "resource" ? C.value.resource : C.value.folder), 1), Yr(" " + R(i.value.name ?? C.value.root) + " / " + R(w(C.value.targetID, { id: i.value.targetID })), 1)])) : Q("", !0)
			]), Z("div", Bf, [Z("nav", {
				class: "language-switcher language-switcher-inline",
				"aria-label": t.value === "en" ? "Interface language" : "界面语言"
			}, [Z("button", {
				type: "button",
				"aria-pressed": t.value === "zh-CN",
				onClick: n[0] ||= (e) => de("zh-CN")
			}, "中文", 8, Hf), Z("button", {
				type: "button",
				"aria-pressed": t.value === "en",
				onClick: n[1] ||= (e) => de("en")
			}, "EN", 8, Uf)], 8, Vf), Z("button", {
				class: "icon-button",
				type: "button",
				"aria-label": C.value.close,
				disabled: l.value,
				onClick: se
			}, R(C.value.close), 9, Wf)])]),
			Z("section", Gf, [
				Z("h3", Kf, R(C.value.createTitle), 1),
				a.value && !a.value.can_create_private_share ? (Y(), X("p", qf, R(C.value.denied), 1)) : a.value && i.value?.targetType === "folder" && !a.value.can_share_folder ? (Y(), X("p", Jf, R(C.value.folderDenied), 1)) : Q("", !0),
				Z("form", {
					class: "share-manager-form",
					onSubmit: xa(M, ["prevent"])
				}, [
					Z("label", null, [Z("span", null, R(C.value.expiry), 1), K(Z("input", {
						"onUpdate:modelValue": n[2] ||= (e) => f.value = e,
						name: "share-expiry",
						type: "datetime-local",
						step: "1",
						required: ""
					}, null, 512), [[$, f.value]])]),
					Z("label", null, [
						Z("span", null, R(C.value.downloads), 1),
						K(Z("input", {
							"onUpdate:modelValue": n[3] ||= (e) => p.value = e,
							name: "share-max-downloads",
							type: "number",
							min: "1",
							max: a.value?.max_share_downloads || void 0,
							step: "1",
							inputmode: "numeric"
						}, null, 8, Yf), [[$, p.value]]),
						Z("small", null, R(a.value?.max_share_downloads ? w(C.value.limited, { max: a.value.max_share_downloads }) : C.value.unlimited), 1)
					]),
					Z("button", {
						class: "button button-primary",
						type: "submit",
						disabled: l.value || c.value || v.value || !a.value?.can_create_private_share || i.value?.targetType === "folder" && !a.value.can_share_folder
					}, R(l.value ? C.value.creating : C.value.create), 9, Xf)
				], 32),
				b.value ? (Y(), X("p", {
					key: 2,
					class: ce(["status-line", { error: y.value === "error" || y.value === "uncertain" }]),
					role: y.value === "error" ? "alert" : "status"
				}, R(b.value), 11, Zf)) : Q("", !0),
				m.value ? (Y(), X("aside", {
					key: 3,
					ref_key: "capabilityPanel",
					ref: x,
					class: "share-manager-capability",
					tabindex: "-1",
					"aria-live": "polite"
				}, [
					Z("p", Qf, R(C.value.once), 1),
					Z("div", null, [
						Z("strong", null, R(C.value.detail), 1),
						Z("output", null, R(m.value.detail_url), 1),
						Z("button", {
							class: "button button-secondary",
							type: "button",
							onClick: n[4] ||= (e) => ie(m.value.detail_url, "detail")
						}, R(h.value === "detail" ? C.value.copied : C.value.copy), 1)
					]),
					m.value.download_url ? (Y(), X("div", $f, [
						Z("strong", null, R(C.value.direct), 1),
						Z("output", null, R(m.value.download_url), 1),
						Z("button", {
							class: "button button-secondary",
							type: "button",
							onClick: n[5] ||= (e) => ie(m.value.download_url, "download")
						}, R(h.value === "download" ? C.value.copied : C.value.copy), 1)
					])) : Q("", !0),
					Z("button", {
						class: "button button-quiet",
						type: "button",
						onClick: te
					}, R(C.value.dismiss), 1)
				], 512)) : Q("", !0)
			]),
			Z("section", ep, [
				Z("div", tp, [Z("h3", np, R(C.value.issued), 1), Z("button", {
					class: "button button-quiet",
					type: "button",
					disabled: s.value || l.value,
					onClick: n[6] ||= (e) => A(!1)
				}, R(C.value.refresh), 9, rp)]),
				s.value && !o.value.length ? (Y(), X("p", ip, R(C.value.loading), 1)) : o.value.length ? (Y(), X("ul", op, [(Y(!0), X(J, null, q(o.value, (e) => (Y(), X("li", {
					key: e.id,
					class: ce({ current: i.value && e.target_type === i.value.targetType && e.target_id === i.value.targetID })
				}, [
					Z("div", sp, [
						Z("strong", null, R(w(C.value.share, { id: e.id })), 1),
						Z("span", null, R(oe(e)), 1),
						Z("span", {
							class: "share-manager-state",
							"data-state": e.status
						}, R(P(e.status)), 9, cp)
					]),
					Z("dl", null, [
						Z("div", null, [Z("dt", null, R(C.value.created), 1), Z("dd", null, R(ae(e.created_at)), 1)]),
						Z("div", null, [Z("dt", null, R(C.value.expires), 1), Z("dd", null, R(ae(e.expires_at)), 1)]),
						Z("div", null, [Z("dt", null, R(C.value.views), 1), Z("dd", null, R(e.page_views), 1)]),
						Z("div", null, [Z("dt", null, R(C.value.used), 1), Z("dd", null, R(e.consumed_downloads), 1)]),
						Z("div", null, [Z("dt", null, R(C.value.remaining), 1), Z("dd", null, R(e.remaining_downloads ?? C.value.unlimitedValue), 1)])
					]),
					e.status === "revoked" ? Q("", !0) : (Y(), X("button", {
						key: 0,
						class: "button button-danger",
						type: "button",
						disabled: l.value || _.value.includes(e.id),
						onClick: (t) => N(e)
					}, R(l.value && g.value === e.id ? C.value.revoking : g.value === e.id ? C.value.confirm : C.value.revoke), 9, lp))
				], 2))), 128))])) : (Y(), X("p", ap, R(C.value.empty), 1)),
				u.value ? (Y(), X("button", {
					key: 3,
					class: "button button-secondary share-manager-more",
					type: "button",
					disabled: s.value || l.value,
					onClick: n[7] ||= (e) => A(!0)
				}, R(C.value.more), 9, up)) : Q("", !0)
			])
		], 544));
	}
}), fp = [
	"upload:file",
	"upload:image",
	"publish:public"
];
function pp(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function mp(e, t) {
	let n = [...t].sort(), r = Object.keys(e).sort();
	return r.length === n.length && r.every((e, t) => e === n[t]);
}
function hp(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function gp(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function _p(e) {
	return typeof e == "string" && e.trim() === e && e.length > 0 && [...e].length <= 255 && !/\p{Cc}/u.test(e);
}
function vp(e) {
	return Array.isArray(e) && e.length > 0 && e.length <= fp.length && e.every((e) => typeof e == "string" && fp.includes(e)) && new Set(e).size === e.length;
}
function yp(e) {
	let t = pp(e);
	if (!t || !mp(t, [
		"id",
		"name",
		"scopes",
		"expires_at",
		"last_used_at",
		"revoked_at",
		"created_at"
	]) || !hp(t.id) || !_p(t.name) || !vp(t.scopes) || !gp(t.expires_at) || !(t.last_used_at === null || gp(t.last_used_at)) || !(t.revoked_at === null || gp(t.revoked_at)) || !gp(t.created_at)) throw Error("invalid token response");
	return t;
}
function bp(e, t = null) {
	let n = pp(e);
	if (!n || !mp(n, [
		"tokens",
		"has_more",
		"next_before_id"
	]) || !Array.isArray(n.tokens) || typeof n.has_more != "boolean" || !(n.next_before_id === null || hp(n.next_before_id)) || n.has_more !== (n.next_before_id !== null)) throw Error("invalid token list response");
	let r = n.tokens.map(yp);
	if (!(t === null || hp(t)) || r.some((e) => t !== null && e.id >= t) || new Set(r.map((e) => e.id)).size !== r.length || r.some((e, t) => t > 0 && e.id >= r[t - 1].id) || n.has_more && (r.length === 0 || n.next_before_id !== r.at(-1)?.id)) throw Error("invalid token list response");
	return {
		tokens: r,
		has_more: n.has_more,
		next_before_id: n.next_before_id
	};
}
function xp(e) {
	let t = pp(e);
	if (!t || !mp(t, ["token", "secret"]) || typeof t.secret != "string" || !/^gfp_v2_[A-Za-z0-9_-]{21}[AQgw]_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(t.secret)) throw Error("invalid token creation response");
	return {
		token: yp(t.token),
		secret: t.secret
	};
}
function Sp(e, t) {
	let n = pp(e);
	if (!hp(t) || !n || !mp(n, ["revoked_token_id"]) || n.revoked_token_id !== t) throw Error("invalid token revocation response");
	return t;
}
//#endregion
//#region src/TokenPanel.vue?vue&type=script&setup=true&lang.ts
var Cp = {
	class: "token-panel",
	"aria-labelledby": "token-title"
}, wp = { class: "token-heading" }, Tp = { class: "sequence" }, Ep = { id: "token-title" }, Dp = ["disabled"], Op = ["placeholder"], kp = ["value"], Ap = ["disabled"], jp = {
	key: 0,
	class: "status-line error",
	role: "alert"
}, Mp = {
	id: "token-secret-title",
	class: "one-time-label"
}, Np = { class: "token-actions" }, Pp = {
	key: 2,
	class: "status-line",
	role: "status"
}, Fp = {
	key: 3,
	class: "token-empty"
}, Ip = {
	key: 4,
	class: "token-list",
	"aria-live": "polite"
}, Lp = { class: "token-name" }, Rp = ["data-state"], zp = { class: "token-scopes" }, Bp = ["disabled", "onClick"], Vp = ["disabled"], Hp = /* @__PURE__ */ Cn({
	__name: "TokenPanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G(!1), o = /* @__PURE__ */ G([]), s = /* @__PURE__ */ G(!1), c = /* @__PURE__ */ G(null), l = /* @__PURE__ */ G(""), u = /* @__PURE__ */ G(""), d = /* @__PURE__ */ G(["upload:file"]), f = /* @__PURE__ */ G(""), p = /* @__PURE__ */ G(null), m = /* @__PURE__ */ G(!1), h = /* @__PURE__ */ G(null), g = /* @__PURE__ */ G(null), _ = /* @__PURE__ */ G(null), v = 0, y = yi(() => t.value === "en" ? {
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
			f.value = "", p.value = null, m.value = !1;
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
				let r = e ? c.value : null, i = bp(await window.gfsTokenAPI.list(r), r);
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
				let t = xp(await window.gfsTokenAPI.create({
					name: l.value,
					scopes: d.value,
					expires_at: e.toISOString()
				}));
				if (!n.value || s !== v) return;
				o.value = [t.token, ...o.value.filter((e) => e.id !== t.token.id)], f.value = t.secret, p.value = t.token.id, x(), await nn(), _.value?.focus();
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
				if (Sp(await window.gfsTokenAPI.revoke(e.id), e.id), !n.value || t !== v) return;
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
			let e = f.value, t = p.value, n = !1;
			if (navigator.clipboard) try {
				await navigator.clipboard.writeText(e), n = !0;
			} catch {
				n = !1;
			}
			if (!n) {
				let t = document.createElement("textarea");
				t.value = e, t.className = "token-copy-field", t.setAttribute("readonly", ""), document.body.append(t);
				try {
					t.select(), n = document.execCommand("copy");
				} finally {
					t.remove();
				}
			}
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
		return Nn(() => {
			x(), window.addEventListener("gfs:session", A), window.addEventListener("gfs:locale", j), window.addEventListener("pagehide", M), window.addEventListener("pageshow", M), document.getElementById("app-view")?.hidden === !1 && (n.value = !0, T());
		}), Pn(() => {
			C(), window.removeEventListener("gfs:session", A), window.removeEventListener("gfs:locale", j), window.removeEventListener("pagehide", M), window.removeEventListener("pageshow", M);
		}), (e, t) => (Y(), X("section", Cp, [
			Z("header", wp, [Z("div", null, [
				Z("p", Tp, R(y.value.sequence), 1),
				Z("h2", Ep, R(y.value.title), 1),
				Z("p", null, R(y.value.description), 1)
			]), Z("button", {
				class: "button button-quiet",
				type: "button",
				disabled: r.value || i.value,
				onClick: t[0] ||= (e) => T(!1)
			}, R(y.value.refresh), 9, Dp)]),
			Z("form", {
				class: "token-form",
				onSubmit: xa(te, ["prevent"])
			}, [
				Z("label", null, [Z("span", null, R(y.value.name), 1), K(Z("input", {
					"onUpdate:modelValue": t[1] ||= (e) => l.value = e,
					name: "token-name",
					type: "text",
					maxlength: "255",
					placeholder: y.value.nameHint,
					required: ""
				}, null, 8, Op), [[
					$,
					l.value,
					void 0,
					{ trim: !0 }
				]])]),
				Z("label", null, [Z("span", null, R(y.value.expiry), 1), K(Z("input", {
					"onUpdate:modelValue": t[2] ||= (e) => u.value = e,
					name: "token-expiry",
					type: "datetime-local",
					required: ""
				}, null, 512), [[$, u.value]])]),
				Z("fieldset", null, [Z("legend", null, R(y.value.scopes), 1), (Y(!0), X(J, null, q(zt(fp), (e) => (Y(), X("label", {
					key: e,
					class: "token-scope"
				}, [
					K(Z("input", {
						"onUpdate:modelValue": t[3] ||= (e) => d.value = e,
						type: "checkbox",
						value: e
					}, null, 8, kp), [[fa, d.value]]),
					Z("span", null, R(k(e)), 1),
					Z("code", null, R(e), 1)
				]))), 128))]),
				Z("button", {
					class: "button button-primary",
					type: "submit",
					disabled: i.value || r.value
				}, R(i.value ? y.value.creating : y.value.create), 9, Ap)
			], 32),
			a.value ? (Y(), X("p", jp, R(g.value === "permission" ? y.value.permission : g.value === "scope" ? y.value.scopeRequired : g.value === "expiry" ? y.value.expiryInvalid : y.value.error), 1)) : Q("", !0),
			f.value ? (Y(), X("aside", {
				key: 1,
				ref_key: "secretPanel",
				ref: _,
				class: "token-secret",
				"aria-labelledby": "token-secret-title",
				role: "status",
				"aria-live": "polite",
				tabindex: "-1"
			}, [Z("div", null, [Z("p", Mp, R(y.value.secretTitle), 1), Z("output", null, R(f.value), 1)]), Z("div", Np, [Z("button", {
				class: "button button-secondary",
				type: "button",
				onClick: ne
			}, R(m.value ? y.value.copied : y.value.copy), 1), Z("button", {
				class: "button button-quiet",
				type: "button",
				onClick: S
			}, R(y.value.dismiss), 1)])], 512)) : Q("", !0),
			r.value && o.value.length === 0 ? (Y(), X("p", Pp, R(y.value.loading), 1)) : !r.value && o.value.length === 0 ? (Y(), X("p", Fp, R(y.value.empty), 1)) : (Y(), X("ul", Ip, [(Y(!0), X(J, null, q(o.value, (e) => (Y(), X("li", { key: e.id }, [
				Z("div", Lp, [Z("strong", null, R(e.name), 1), Z("span", { "data-state": D(e) }, R(D(e)), 9, Rp)]),
				Z("div", zp, [(Y(!0), X(J, null, q(e.scopes, (e) => (Y(), X("code", { key: e }, R(e), 1))), 128))]),
				Z("dl", null, [
					Z("div", null, [Z("dt", null, R(y.value.created), 1), Z("dd", null, R(O(e.created_at)), 1)]),
					Z("div", null, [Z("dt", null, R(y.value.expires), 1), Z("dd", null, R(O(e.expires_at)), 1)]),
					Z("div", null, [Z("dt", null, R(y.value.lastUsed), 1), Z("dd", null, R(O(e.last_used_at)), 1)])
				]),
				e.revoked_at ? Q("", !0) : (Y(), X("button", {
					key: 0,
					class: "button button-quiet",
					type: "button",
					disabled: i.value || r.value,
					onClick: (t) => E(e)
				}, R(i.value && h.value === e.id ? y.value.revoking : h.value === e.id ? y.value.confirmRevoke : y.value.revoke), 9, Bp))
			]))), 128))])),
			s.value ? (Y(), X("button", {
				key: 5,
				class: "button button-secondary token-more",
				type: "button",
				disabled: r.value || i.value,
				onClick: t[4] ||= (e) => T(!0)
			}, R(y.value.loadMore), 9, Vp)) : Q("", !0)
		]));
	}
});
//#endregion
//#region src/uploads.ts
function Up(e) {
	return typeof e == "object" && e && !Array.isArray(e) ? e : null;
}
function Wp(e, t) {
	let n = Object.keys(e).sort(), r = [...t].sort();
	return n.length === r.length && n.every((e, t) => e === r[t]);
}
function Gp(e) {
	return Number.isSafeInteger(e) && Number(e) > 0;
}
function Kp(e) {
	if (typeof e != "string") return !1;
	let t = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(e), n = new Date(e);
	return !!t && !Number.isNaN(n.getTime()) && n.getUTCFullYear() === Number(t?.[1]) && n.getUTCMonth() + 1 === Number(t?.[2]) && n.getUTCDate() === Number(t?.[3]) && n.getUTCHours() === Number(t?.[4]) && n.getUTCMinutes() === Number(t?.[5]) && n.getUTCSeconds() === Number(t?.[6]);
}
function qp(e, t) {
	return typeof e == "string" && [...e].length <= t && !/\p{Cc}/u.test(e);
}
function Jp(e) {
	return qp(e, 1024) && new TextEncoder().encode(e).length <= 1024 && e.trim() === e && !/[\\/]/.test(e);
}
function Yp(e) {
	if (typeof e != "string") return !1;
	try {
		let t = new URL(e);
		return (t.protocol === "https:" || t.protocol === "http:") && t.username === "" && t.password === "";
	} catch {
		return !1;
	}
}
function Xp(e, t, n, r = "file") {
	let i = Up(e), a = i && Up(i.resource), o = a?.tag_ids;
	if (!i || !Wp(i, ["resource"]) || !a || !Wp(a, [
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
	]) || !Gp(a.id) || !Gp(a.folder_id) || a.name !== t.name || !Jp(a.name) || !qp(a.title, 255) || !qp(a.description, 4096) || !Array.isArray(o) || o.length > 100 || o.some((e, t) => !Gp(e) || t > 0 && Number(e) <= Number(o[t - 1])) || a.type !== r || a.state !== "active" || !Number.isSafeInteger(a.size_bytes) || Number(a.size_bytes) < 0 || a.size_bytes !== t.size || !Kp(a.created_at) || !Kp(a.updated_at) || n !== void 0 && (a.folder_id !== n.folderID || a.title !== n.title || a.description !== n.description || o.length !== n.tagIDs.length || o.some((e, t) => e !== n.tagIDs[t]))) throw Error("invalid upload response");
	return a;
}
function Zp(e, t, n, r) {
	let i = Up(e);
	if (!i || !Wp(i, [
		"resource",
		"public_id",
		"url"
	]) || (r ? typeof i.public_id != "string" || !/^[A-Za-z0-9_-]{43}$/.test(i.public_id) || !Yp(i.url) : i.public_id !== null || i.url !== null)) throw Error("invalid image upload response");
	return {
		resource: Xp({ resource: i.resource }, t, n),
		public_id: i.public_id,
		url: i.url
	};
}
function Qp(e) {
	let t = Up(e), n = (t && Up(t.payload))?.resource_id;
	return {
		status: t && Number.isInteger(t.status) ? Number(t.status) : 0,
		code: t && typeof t.code == "string" ? t.code : "",
		resourceID: Gp(n) ? n : null
	};
}
//#endregion
//#region src/UploadPanel.vue?vue&type=script&setup=true&lang.ts
var $p = {
	class: "upload-panel",
	"aria-labelledby": "upload-title"
}, em = { class: "panel-heading" }, tm = { class: "sequence" }, nm = { id: "upload-title" }, rm = { class: "upload-work" }, im = ["disabled"], am = {
	key: 0,
	value: null
}, om = ["value"], sm = { class: "upload-description" }, cm = { class: "upload-tags" }, lm = ["value"], um = { class: "drop-copy" }, dm = ["aria-label", "disabled"], fm = ["disabled"], pm = { class: "upload-description" }, mm = ["disabled"], hm = ["disabled"], gm = {
	key: 0,
	class: "upload-queue-heading"
}, _m = ["disabled"], vm = {
	key: 1,
	class: "upload-empty"
}, ym = {
	key: 2,
	class: "upload-list",
	"aria-live": "polite"
}, bm = ["data-state"], xm = { class: "upload-file" }, Sm = ["value", "aria-label"], Cm = { class: "upload-result" }, wm = {
	key: 1,
	class: "upload-error",
	role: "alert"
}, Tm = { class: "upload-actions" }, Em = ["onClick"], Dm = ["onClick"], Om = ["onClick"], km = {
	key: 2,
	class: "image-link-tools"
}, Am = ["onClick"], jm = 2, Mm = /* @__PURE__ */ Cn({
	__name: "UploadPanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G([]), a = /* @__PURE__ */ G(null), o = /* @__PURE__ */ G(null), s = /* @__PURE__ */ G([]), c = /* @__PURE__ */ G([]), l = /* @__PURE__ */ G(""), u = /* @__PURE__ */ G(""), d = /* @__PURE__ */ G([]), f = /* @__PURE__ */ G(!1), p = /* @__PURE__ */ G("note.txt"), m = /* @__PURE__ */ G(""), h = 1, g = 0, _ = 0, v = !1, y = !1, b = /* @__PURE__ */ new Map(), x = yi(() => t.value === "en" ? {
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
			copied: "已复制",
			copyFailed: "复制失败"
		}), S = yi(() => i.value.some((e) => e.state === "queued" || e.state === "uploading" || e.state === "processing")), C = yi(() => i.value.some((e) => e.state === "succeeded" || e.state === "failed"));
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
			!p.value.endsWith(".txt") || new TextEncoder().encode(m.value).length > 1 << 20 || (te([new File([m.value], p.value, { type: "text/plain" })], !0), m.value = "");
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
				for (; g < jm;) {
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
				let a = await i.promise, o = e.image ? Zp(a, e.file, e.metadata, e.imagePublish) : null, s = o ? o.resource : Xp(a, e.file, e.metadata, e.text ? "text" : "file");
				if (t !== _ || !n.value) return;
				e.resourceID = s.id, e.progress = 100, e.state = "succeeded", e.imageURL = o?.url ?? null, v = !0;
			} catch (r) {
				if (t !== _ || !n.value) return;
				let i = Qp(r);
				e.errorCode = i.code, e.errorStatus = i.status, e.resourceID = i.resourceID, e.state = i.code === "commit_unknown" || i.code === "response_contract_mismatch" || [
					0,
					502,
					503,
					504
				].includes(i.status) ? "unknown" : "failed";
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
		async function re(e) {
			if (e.state !== "unknown" || e.resourceID === null) return;
			let t = _;
			e.state = "checking";
			try {
				let r = Xp(await window.gfsUploadAPI.recheck(e.resourceID), e.file, e.metadata, e.text ? "text" : "file");
				if (t !== _ || !n.value) return;
				e.resourceID = r.id, e.progress = 100, e.state = "succeeded", v = !0, k();
			} catch (r) {
				if (t !== _ || !n.value) return;
				let i = Qp(r);
				e.errorCode = i.status === 404 ? "not_found" : i.code, e.errorStatus = i.status, e.state = "unknown";
			}
		}
		function N(e) {
			e.state !== "uploading" && e.state !== "processing" && e.state !== "queued" && e.state !== "checking" && (i.value = i.value.filter((t) => t.id !== e.id));
		}
		function ie() {
			i.value = i.value.filter((e) => e.state !== "succeeded" && e.state !== "failed");
		}
		function P(e) {
			return e.state === "uploading" ? e.progress === null ? x.value.uploading : `${x.value.uploading} ${e.progress}%` : e.state === "succeeded" && e.resourceID !== null ? `${x.value.succeeded} / ${w(x.value.resource, { id: e.resourceID })}` : x.value[e.state];
		}
		function ae(e) {
			return e.state === "unknown" ? e.errorCode === "not_found" ? x.value.notFound : e.resourceID === null ? x.value.uncertainNoID : w(x.value.uncertain, { id: e.resourceID }) : e.errorCode === "permission_denied" ? x.value.permission : e.errorCode === "quota_exceeded" ? x.value.quota : e.errorCode === "invalid_request" ? e.errorStatus === 413 ? x.value.large : x.value.invalid : e.errorCode === "rate_limited" || e.errorStatus === 429 ? x.value.rate : e.errorCode === "insufficient_storage" || e.errorStatus === 507 ? x.value.storage : e.errorCode === "service_unavailable" || e.errorStatus === 503 ? x.value.unavailable : x.value.generic;
		}
		function oe() {
			_++;
			for (let e of b.values()) e();
			b.clear(), g = 0, v = !1, y = !1, r.value = !1, i.value = [], o.value = null, s.value = [], c.value = [], l.value = "", u.value = "", d.value = [], f.value = !1, p.value = "note.txt", m.value = "", a.value && (a.value.value = ""), T();
		}
		function F(e) {
			n.value = !!e.detail?.authenticated, oe();
		}
		function se(e) {
			t.value = e.detail?.locale === "en" ? "en" : "zh-CN";
		}
		function le(e) {
			let t = e.detail;
			if (!t || !Number.isSafeInteger(t.folderID) || Number(t.folderID) <= 0 || !Array.isArray(t.folders) || !Array.isArray(t.tags)) return;
			s.value = t.folders, c.value = t.tags, o.value = Number(t.folderID);
			let n = new Set(c.value.map((e) => e.id));
			d.value = d.value.filter((e) => n.has(e));
		}
		function I(e) {
			e.persisted && (oe(), location.reload());
		}
		return Nn(() => {
			window.addEventListener("gfs:session", F), window.addEventListener("gfs:locale", se), window.addEventListener("gfs:library-context", le), window.addEventListener("pagehide", oe), window.addEventListener("pageshow", I), document.addEventListener("paste", O), document.getElementById("app-view")?.hidden === !1 && (n.value = !0);
		}), Pn(() => {
			oe(), window.removeEventListener("gfs:session", F), window.removeEventListener("gfs:locale", se), window.removeEventListener("gfs:library-context", le), window.removeEventListener("pagehide", oe), window.removeEventListener("pageshow", I), document.removeEventListener("paste", O);
		}), (e, t) => (Y(), X("section", $p, [
			t[11] ||= Z("div", {
				class: "panel-index",
				"aria-hidden": "true"
			}, "01", -1),
			Z("div", em, [
				Z("p", tm, R(x.value.sequence), 1),
				Z("h2", nm, R(x.value.title), 1),
				Z("p", null, R(x.value.description), 1)
			]),
			Z("div", rm, [
				Z("fieldset", {
					class: "upload-metadata",
					disabled: S.value || o.value === null
				}, [
					Z("legend", null, R(x.value.metadata), 1),
					Z("label", null, [Z("span", null, R(x.value.target), 1), K(Z("select", { "onUpdate:modelValue": t[0] ||= (e) => o.value = e }, [o.value === null ? (Y(), X("option", am, R(x.value.loadingFolders), 1)) : Q("", !0), (Y(!0), X(J, null, q(s.value, (e) => (Y(), X("option", {
						key: e.id,
						value: e.id
					}, R(e.name ?? "/"), 9, om))), 128))], 512), [[
						ma,
						o.value,
						void 0,
						{ number: !0 }
					]])]),
					Z("label", null, [Z("span", null, R(x.value.resourceTitle), 1), K(Z("input", {
						"onUpdate:modelValue": t[1] ||= (e) => l.value = e,
						type: "text",
						maxlength: "255"
					}, null, 512), [[$, l.value]])]),
					Z("label", sm, [Z("span", null, R(x.value.resourceDescription), 1), K(Z("textarea", {
						"onUpdate:modelValue": t[2] ||= (e) => u.value = e,
						maxlength: "4096",
						rows: "2"
					}, null, 512), [[$, u.value]])]),
					Z("label", null, [K(Z("input", {
						"onUpdate:modelValue": t[3] ||= (e) => f.value = e,
						type: "checkbox"
					}, null, 512), [[fa, f.value]]), Yr(" " + R(x.value.publishImages), 1)]),
					Z("div", cm, [Z("span", null, R(x.value.tags), 1), (Y(!0), X(J, null, q(c.value, (e) => (Y(), X("label", { key: e.id }, [K(Z("input", {
						"onUpdate:modelValue": t[4] ||= (e) => d.value = e,
						type: "checkbox",
						value: e.id
					}, null, 8, lm), [[fa, d.value]]), Yr(" " + R(e.name), 1)]))), 128))])
				], 8, im),
				Z("label", {
					class: ce(["drop-zone", { "drag-active": r.value }]),
					onDragenter: t[5] ||= xa((e) => r.value = !0, ["prevent"]),
					onDragover: t[6] ||= xa((e) => r.value = !0, ["prevent"]),
					onDragleave: t[7] ||= xa((e) => r.value = !1, ["prevent"]),
					onDrop: xa(D, ["prevent"])
				}, [
					t[10] ||= Z("span", {
						class: "drop-glyph",
						"aria-hidden": "true"
					}, "+", -1),
					Z("span", um, [Z("strong", null, R(x.value.choose), 1), Z("span", null, R(x.value.paste), 1)]),
					Z("input", {
						ref_key: "input",
						ref: a,
						type: "file",
						multiple: "",
						"aria-label": x.value.choose,
						disabled: o.value === null,
						onChange: ne
					}, null, 40, dm)
				], 34),
				Z("form", {
					class: "upload-metadata",
					onSubmit: xa(E, ["prevent"])
				}, [
					Z("label", null, [Z("span", null, R(x.value.textName), 1), K(Z("input", {
						"onUpdate:modelValue": t[8] ||= (e) => p.value = e,
						type: "text",
						required: "",
						maxlength: "255",
						pattern: ".*\\.txt",
						disabled: S.value || o.value === null
					}, null, 8, fm), [[$, p.value]])]),
					Z("label", pm, [Z("span", null, R(x.value.textBody), 1), K(Z("textarea", {
						"onUpdate:modelValue": t[9] ||= (e) => m.value = e,
						rows: "4",
						maxlength: "1048576",
						disabled: S.value || o.value === null
					}, null, 8, mm), [[$, m.value]])]),
					Z("button", {
						class: "button button-secondary",
						type: "submit",
						disabled: S.value || o.value === null
					}, R(x.value.createText), 9, hm)
				], 32),
				i.value.length ? (Y(), X("header", gm, [Z("strong", null, R(x.value.queue), 1), C.value ? (Y(), X("button", {
					key: 0,
					class: "button button-quiet",
					type: "button",
					disabled: S.value,
					onClick: ie
				}, R(x.value.clear), 9, _m)) : Q("", !0)])) : (Y(), X("p", vm, R(x.value.empty), 1)),
				i.value.length ? (Y(), X("ul", ym, [(Y(!0), X(J, null, q(i.value, (e) => (Y(), X("li", {
					key: e.id,
					"data-state": e.state
				}, [
					Z("div", xm, [Z("strong", null, R(e.file.name), 1), Z("span", null, R(ee(e.file.size)) + " / " + R(s.value.find((t) => t.id === e.metadata.folderID)?.name ?? "/"), 1)]),
					e.state === "uploading" || e.state === "processing" ? (Y(), X("progress", {
						key: 0,
						max: "100",
						value: e.progress ?? void 0,
						"aria-label": w(x.value.progress, { name: e.file.name })
					}, null, 8, Sm)) : Q("", !0),
					Z("p", Cm, R(P(e)), 1),
					e.state === "failed" || e.state === "unknown" ? (Y(), X("p", wm, R(ae(e)), 1)) : Q("", !0),
					Z("div", Tm, [
						e.state === "failed" ? (Y(), X("button", {
							key: 0,
							class: "button button-secondary",
							type: "button",
							onClick: (t) => M(e)
						}, R(x.value.retry), 9, Em)) : Q("", !0),
						e.state === "unknown" && e.resourceID !== null ? (Y(), X("button", {
							key: 1,
							class: "button button-secondary",
							type: "button",
							onClick: (t) => re(e)
						}, R(x.value.recheck), 9, Dm)) : Q("", !0),
						e.state === "succeeded" || e.state === "failed" || e.state === "unknown" ? (Y(), X("button", {
							key: 2,
							class: "button button-quiet",
							type: "button",
							onClick: (t) => N(e)
						}, R(x.value.remove), 9, Om)) : Q("", !0)
					]),
					e.imageURL ? (Y(), X("div", km, [(Y(!0), X(J, null, q(Object.entries(zt(oo)(e.imageURL, e.file.name)), (t) => (Y(), X("button", {
						key: t[0],
						class: "button button-quiet",
						type: "button",
						onClick: (n) => zt(ao)(t[1]).then((n) => e.copyState = n ? t[0] : "failed")
					}, R(e.copyState === t[0] ? x.value.copied : e.copyState === "failed" ? x.value.copyFailed : t[0] === "url" ? x.value.copyURL : t[0] === "markdown" ? x.value.copyMarkdown : t[0] === "html" ? x.value.copyHTML : x.value.copyBBCode), 9, Am))), 128))])) : Q("", !0)
				], 8, bm))), 128))])) : Q("", !0)
			])
		]));
	}
}), Nm = {
	class: "usage-panel",
	"aria-labelledby": "usage-title"
}, Pm = { class: "usage-heading" }, Fm = { class: "sequence" }, Im = { id: "usage-title" }, Lm = ["disabled"], Rm = {
	key: 0,
	class: "status-line",
	role: "status"
}, zm = {
	key: 1,
	class: "status-line error",
	role: "alert"
}, Bm = {
	key: 2,
	class: "usage-grid"
}, Vm = { class: "usage-card" }, Hm = ["value"], Um = { class: "usage-card" }, Wm = ["value"], Gm = { class: "usage-card usage-card-accent" }, Km = /* @__PURE__ */ Cn({
	__name: "UsagePanel",
	setup(e) {
		let t = /* @__PURE__ */ G(document.documentElement.lang === "en" ? "en" : "zh-CN"), n = /* @__PURE__ */ G(!1), r = /* @__PURE__ */ G(!1), i = /* @__PURE__ */ G(!1), a = /* @__PURE__ */ G(null), o = yi(() => t.value === "en" ? {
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
		}), s = yi(() => a.value ? $a(a.value.storage.committed_bytes, a.value.storage.reserved_bytes, a.value.storage.limit_bytes) : null), c = yi(() => a.value ? $a(a.value.monthly_egress.committed_bytes, a.value.monthly_egress.reserved_bytes, a.value.monthly_egress.limit_bytes) : null), l = (e) => eo(e, t.value), u = (e) => e === 0 ? o.value.unlimited : l(e);
		async function d() {
			if (n.value && !r.value) {
				r.value = !0, i.value = !1;
				try {
					let e = await fetch("/api/v1/me/stats", {
						credentials: "same-origin",
						headers: { Accept: "application/json" }
					});
					if (!e.ok) throw Error("usage request failed");
					a.value = Za(await e.json());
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
		return Nn(() => {
			window.addEventListener("gfs:session", f), window.addEventListener("gfs:locale", p), window.addEventListener("gfs:resources-changed", m), document.getElementById("app-view")?.hidden === !1 && (n.value = !0, d());
		}), Pn(() => {
			window.removeEventListener("gfs:session", f), window.removeEventListener("gfs:locale", p), window.removeEventListener("gfs:resources-changed", m);
		}), (e, t) => (Y(), X("section", Nm, [
			Z("header", Pm, [Z("div", null, [Z("p", Fm, R(o.value.eyebrow), 1), Z("h2", Im, R(o.value.title), 1)]), Z("button", {
				class: "button button-quiet",
				type: "button",
				disabled: r.value,
				onClick: d
			}, R(o.value.refresh), 9, Lm)]),
			r.value && !a.value ? (Y(), X("p", Rm, R(o.value.loading), 1)) : Q("", !0),
			i.value ? (Y(), X("p", zm, R(o.value.error), 1)) : Q("", !0),
			a.value ? (Y(), X("div", Bm, [
				Z("article", Vm, [
					Z("h3", null, R(o.value.storage), 1),
					Z("strong", null, R(l(a.value.storage.committed_bytes)) + " / " + R(u(a.value.storage.limit_bytes)), 1),
					s.value === null ? Q("", !0) : (Y(), X("progress", {
						key: 0,
						value: s.value,
						max: "100"
					}, R(s.value) + "%", 9, Hm)),
					Z("p", null, R(a.value.storage.committed_count) + " " + R(o.value.files) + " · " + R(l(a.value.storage.reserved_bytes)) + " " + R(o.value.reserved), 1)
				]),
				Z("article", Um, [
					Z("h3", null, R(o.value.transfer), 1),
					Z("strong", null, R(l(a.value.monthly_egress.committed_bytes)) + " / " + R(u(a.value.monthly_egress.limit_bytes)), 1),
					c.value === null ? Q("", !0) : (Y(), X("progress", {
						key: 0,
						value: c.value,
						max: "100"
					}, R(c.value) + "%", 9, Wm)),
					Z("p", null, R(l(a.value.monthly_egress.reserved_bytes)) + " " + R(o.value.reserved), 1)
				]),
				Z("article", Gm, [Z("h3", null, R(o.value.bandwidth), 1), Z("strong", null, R(a.value.effective_download_bandwidth_bps === 0 ? o.value.noLimit : l(a.value.effective_download_bandwidth_bps) + "/s"), 1)])
			])) : Q("", !0)
		]));
	}
}), qm = document.getElementById("upload-app"), Jm = document.getElementById("auth-app");
Jm && Ta(ja).mount(Jm), window.dispatchEvent(new Event("gfs:auth-ready")), qm && Ta(Mm).mount(qm);
var Ym = document.getElementById("library-app");
Ym && Ta(wd).mount(Ym);
var Xm = document.getElementById("usage-app");
Xm && Ta(Km).mount(Xm);
var Zm = document.getElementById("token-app");
Zm && Ta(Hp).mount(Zm);
var Qm = document.getElementById("recycle-app");
Qm && Ta(zd).mount(Qm);
var $m = document.getElementById("share-app");
$m && Ta(dp).mount($m);
var eh = document.getElementById("admin-app");
eh && Ta(jl).mount(eh);
var th = document.getElementById("public-app");
th && /^\/s\/gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(location.pathname) ? Ta(Ff).mount(th) : th && (location.pathname === "/" || /^\/r\/[A-Za-z0-9_-]{43}$/.test(location.pathname)) && Ta(Jo).mount(th);
//#endregion
