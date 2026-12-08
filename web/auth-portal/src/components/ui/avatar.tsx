// Contacts-style monogram: a stable hue per person/platform so identities are
// recognisable at a glance. Shared by the console and the account page.
export function avatarHue(seed: string) {
  let h = 7
  for (let i = 0; i < seed.length; i++) h = (h * 31 + seed.charCodeAt(i)) % 360
  return h
}

export function Avatar({ name, seed, size = 28 }: { name: string; seed?: string; size?: number }) {
  const hue = avatarHue(seed || name || '?')
  const label = (name || '?').trim().slice(0, 1).toUpperCase()
  return (
    <span
      aria-hidden="true"
      data-avatar=""
      style={{
        width: size,
        height: size,
        fontSize: Math.round(size * 0.42),
        ['--av-h' as string]: String(hue),
        background: 'linear-gradient(160deg, hsl(var(--av-h) 38% 44%), hsl(calc(var(--av-h) + 28) 42% 30%))',
        boxShadow: 'inset 0 1px 0 rgba(255,255,255,0.28), inset 0 -1px 0 rgba(0,0,0,0.25)',
      }}
      className="grid shrink-0 place-items-center rounded-full font-medium text-[#fff]/95"
    >
      {label}
    </span>
  )
}
