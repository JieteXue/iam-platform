import type { Platform } from '../../admin/api'
import { useListAnimation } from '../../lib/motion'
import { Card, Chevron, Empty, Glyph, Row, Section } from '../../admin/ui'

const go = (hash: string) => { window.location.hash = hash }

export function Platforms({ platforms }: { platforms: Platform[] }) {
  const [listRef] = useListAnimation<HTMLDivElement>()
  return (
    <Section title="Platforms you administer" hint="Open a platform to manage its people, groups, roles and permissions.">
    <Card ref={listRef}>
      {platforms.length === 0 ? (
        <Empty
          icon="shield"
          title="No platforms"
          action={<a href="#/admin/requests" className="text-[12px] text-[#0a84ff] hover:opacity-80">Request a platform →</a>}
        >
          You do not administer any platform yet. Platform administrators are appointed by a platform owner; anyone can ask for a new platform.
        </Empty>
      ) : platforms.map((p) => (
        <Row key={p.id} onClick={() => go(`#/admin/platforms/${p.id}`)}>
          <Glyph name="platform" />
          <div className="min-w-0 flex-1">
            <div className="truncate text-[14px]">{p.name}</div>
            <div className="font-mono text-[11px] text-[#8e8e93]">{p.code}</div>
          </div>
          <Chevron />
        </Row>
      ))}
    </Card>
    </Section>
  )
}
