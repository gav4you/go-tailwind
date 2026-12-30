// A stand-in for vitest that runs the tests of Tailwind without checking anything, for the
// scripts that record what the functions in them return.
export const vitest = `
    // loading: what has to end before all tests are there, because a describe can be async
    const state = (globalThis.__vitest = { names: [], tests: [], loading: [], current: null })
    const chain = (value) => {
      const settle = Promise.resolve(value).then(() => {}, () => {})
      const proxy = new Proxy(function () {}, {
        get: (_, key) => (key === 'then' ? undefined : proxy),
        apply: () => settle,
      })
      return proxy
    }
    export const expect = Object.assign(
      (value) => {
        if (typeof value === 'function') {
          try { value = value() } catch { value = undefined }
        }
        const settled = Promise.resolve(value).then(() => {}, () => {})
        state.current?.pending.push(settled)
        return chain(settled)
      },
      Object.fromEntries(['objectContaining', 'stringContaining', 'any', 'anything', 'arrayContaining',
        'stringMatching', 'extend', 'addSnapshotSerializer', 'assertions'].map((k) => [k, () => undefined])),
    )
    const each = (register) => (table, ...rest) => {
      const rows = Array.isArray(table) && !('raw' in table) ? table : []
      return (name, a, b) => rows.forEach((row, i) =>
        register(name + ' #' + i, (...ctx) => (typeof a === 'function' ? a : b)(...(Array.isArray(row) ? row : [row]), ...ctx)))
    }
    export const describe = (name, fn) => {
      if (typeof fn !== 'function') return
      state.names.push(name)
      const loading = fn()
      state.names.pop()
      if (typeof loading?.then === 'function') state.loading.push(loading)
    }
    describe.each = each(describe)
    describe.skip = () => {}
    describe.only = describe
    describe.concurrent = describe
    export const test = (name, a, b) => {
      const fn = typeof a === 'function' ? a : b
      if (typeof fn === 'function') state.tests.push({ name: [...state.names, name].join(' > '), fn })
    }
    test.each = each(test)
    test.skip = () => {}
    test.todo = () => {}
    test.only = test
    test.concurrent = test
    export const it = test
    export const beforeEach = () => {}
    export const afterEach = () => {}
    export const beforeAll = () => {}
    export const afterAll = () => {}
    const mock = (impl) => {
      const self = Object.assign((...args) => impl?.(...args), {
        mock: { calls: [] },
        mockImplementation(fn) { impl = fn; return self },
        mockReturnValue(value) { impl = () => value; return self },
        mockResolvedValue(value) { impl = async () => value; return self },
        mockReset() {}, mockRestore() {}, mockClear() {},
        [Symbol.dispose ?? Symbol.for('Symbol.dispose')]() {},
      })
      return self
    }
    export const vi = { fn: mock, spyOn: () => mock(), restoreAllMocks() {}, resetAllMocks() {}, mock() {} }
`
