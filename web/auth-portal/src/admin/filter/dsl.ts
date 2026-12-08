import { type FilterGroup, type FilterRefs, type FilterRule, isFilterGroup, REF_FIELDS } from './types'

type Token = { t: 'id' | 'str' | 'num' | 'sym'; v: string }

const SYMS = new Set(['(', ')', '[', ']', ','])

function tokenize(input: string): Token[] {
  const out: Token[] = []
  let i = 0
  while (i < input.length) {
    const c = input[i]
    if (/\s/.test(c)) { i++; continue }
    if (SYMS.has(c)) { out.push({ t: 'sym', v: c }); i++; continue }
    if (c === '"' || c === "'") {
      const quote = c
      i++
      let s = ''
      while (i < input.length && input[i] !== quote) {
        if (input[i] === '\\' && i + 1 < input.length) { s += input[i + 1]; i += 2; continue }
        s += input[i]; i++
      }
      if (i >= input.length) throw new Error('Unterminated string')
      i++
      out.push({ t: 'str', v: s })
      continue
    }
    if (/[0-9]/.test(c)) {
      let s = ''
      while (i < input.length && /[0-9.]/.test(input[i])) { s += input[i]; i++ }
      out.push({ t: 'num', v: s })
      continue
    }
    if (/[A-Za-z_]/.test(c)) {
      let s = ''
      while (i < input.length && /[A-Za-z0-9_]/.test(input[i])) { s += input[i]; i++ }
      out.push({ t: 'id', v: s })
      continue
    }
    throw new Error(`Unexpected character ${JSON.stringify(c)}`)
  }
  return out
}

class Parser {
  private i = 0
  constructor(private toks: Token[], private refs: FilterRefs) {}
  peek(): Token | undefined { return this.toks[this.i] }
  next(): Token { const t = this.toks[this.i++]; if (!t) throw new Error('Unexpected end of expression'); return t }
  expectSym(s: string) { const t = this.next(); if (t.v !== s) throw new Error(`Expected ${s}`) }
  isKw(word: string) { const t = this.peek(); return !!t && t.t === 'id' && t.v.toLowerCase() === word }

  parse(): FilterGroup {
    const node = this.parseOr()
    if (this.i < this.toks.length) throw new Error('Unexpected trailing input')
    return isFilterGroup(node) ? node : { combinator: 'and', rules: [node] }
  }
  parseOr(): FilterGroup | FilterRule {
    const parts = [this.parseAnd()]
    while (this.isKw('or')) { this.next(); parts.push(this.parseAnd()) }
    return parts.length === 1 ? parts[0] : { combinator: 'or', rules: parts }
  }
  parseAnd(): FilterGroup | FilterRule {
    const parts = [this.parseUnary()]
    while (this.isKw('and')) { this.next(); parts.push(this.parseUnary()) }
    return parts.length === 1 ? parts[0] : { combinator: 'and', rules: parts }
  }
  parseUnary(): FilterGroup | FilterRule {
    if (this.isKw('not')) {
      this.next()
      const node = this.parsePrimary()
      return { combinator: 'and', not: true, rules: [node] }
    }
    return this.parsePrimary()
  }
  parsePrimary(): FilterGroup | FilterRule {
    const t = this.peek()
    if (!t) throw new Error('Unexpected end of expression')
    if (t.t === 'sym' && t.v === '(') {
      this.next()
      const node = this.parseOr()
      this.expectSym(')')
      return node
    }
    return this.parseRule()
  }
  parseRule(): FilterRule {
    const field = this.next()
    if (field.t !== 'id') throw new Error('Expected a field name')
    const op = this.next()
    if (op.t !== 'id') throw new Error('Expected an operator')
    const raw = this.parseValue()
    return { field: field.v, operator: op.v, value: this.mapRefIn(field.v, raw) }
  }
  parseValue(): unknown {
    const t = this.next()
    if (t.t === 'str') return t.v
    if (t.t === 'num') return t.v
    if (t.t === 'sym' && t.v === '[') {
      const arr: unknown[] = []
      if (!(this.peek()?.v === ']')) {
        arr.push(this.parseValue())
        while (this.peek()?.v === ',') { this.next(); arr.push(this.parseValue()) }
      }
      this.expectSym(']')
      return arr
    }
    if (t.t === 'id') return t.v
    throw new Error('Expected a value')
  }
  mapRefIn(field: string, value: unknown): unknown {
    if (!REF_FIELDS.has(field)) return value
    const list = field === 'in_group' ? this.refs.groups : field === 'in_platform' ? this.refs.platforms : this.refs.roles
    if (typeof value !== 'string') return value
    const hit = (list ?? []).find((x) => x.code === value || x.id === value || x.name === value)
    return hit ? hit.id : value
  }
}

export function parseDsl(input: string, refs: FilterRefs = {}): FilterGroup {
  const text = input.trim()
  if (!text) return { combinator: 'and', rules: [] }
  return new Parser(tokenize(text), refs).parse()
}

function refCode(field: string, id: unknown, refs: FilterRefs): string {
  if (typeof id !== 'string') return String(id ?? '')
  const list = field === 'in_group' ? refs.groups : field === 'in_platform' ? refs.platforms : refs.roles
  const hit = (list ?? []).find((x) => x.id === id)
  return hit ? hit.code : id
}

function literal(v: unknown): string {
  if (Array.isArray(v)) return `[${v.map(literal).join(', ')}]`
  if (typeof v === 'number') return String(v)
  return JSON.stringify(String(v ?? ''))
}

function stringifyNode(node: FilterGroup | FilterRule, refs: FilterRefs, depth: number): string {
  if (isFilterGroup(node)) {
    const body = (node.rules ?? [])
      .map((r) => stringifyNode(r, refs, depth + 1))
      .join(node.combinator === 'or' ? ' or ' : ' and ')
    const wrapped = depth > 0 ? `(${body})` : body
    return node.not ? `not ${wrapped}` : wrapped
  }
  const value = REF_FIELDS.has(node.field) ? refCode(node.field, node.value, refs) : node.value
  return `${node.field} ${node.operator} ${literal(value)}`
}

export function stringifyDsl(node: FilterGroup, refs: FilterRefs = {}): string {
  return stringifyNode(node, refs, 0)
}
