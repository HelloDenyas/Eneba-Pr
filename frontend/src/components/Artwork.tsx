import { useState } from 'react'
import type { CSSProperties } from 'react'

type Props = {
  source: string
  title: string
  variant?: 'cover' | 'banner'
  eager?: boolean
}

export function Artwork({ source, title, variant = 'cover', eager = false }: Props) {
  const [unavailable, setUnavailable] = useState(false)
  const hue = 228 + [...title].reduce((sum, character) => sum + character.charCodeAt(0), 0) % 106

  return (
    <div
      className={'artwork artwork--' + variant}
      style={{ '--art-hue': hue } as CSSProperties}
      aria-hidden="true"
    >
      <div className="artwork-shape" />
      {variant === 'cover' && <span className="artwork-title">{title}</span>}
      {source && !unavailable && (
        <img src={source} alt="" loading={eager ? 'eager' : 'lazy'} decoding="async" onError={() => setUnavailable(true)} />
      )}
    </div>
  )
}
