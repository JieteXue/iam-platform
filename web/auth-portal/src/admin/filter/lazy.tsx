import { lazy, Suspense } from 'react'

// The rule editor pulls in react-querybuilder; keep it out of the initial
// console chunk and load it the first time someone opens a rule editor.
const LazyFilterBuilder = lazy(() => import('./FilterBuilder').then((m) => ({ default: m.FilterBuilder })))

export function FilterBuilder(props: any) {
  return (
    <Suspense fallback={<div className="py-6 text-center text-[11px] text-[#6e6e73]">Loading rule editor…</div>}>
      <LazyFilterBuilder {...props} />
    </Suspense>
  )
}
