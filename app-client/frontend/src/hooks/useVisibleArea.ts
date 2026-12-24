import { useEffect, useState } from 'react'
import type { CSSProperties } from 'react'

/**
 * Styles that shrink a full-screen overlay to what a phone's on-screen keyboard
 * leaves free. Browsers slide the keyboard over the page without telling the
 * layout, so a dialog would otherwise keep its buttons underneath it. Empty
 * while no keyboard is up, which on a computer is always.
 */
export function useVisibleArea(): CSSProperties {
  const [area, setArea] = useState<CSSProperties>({})

  useEffect(() => {
    const vv = window.visualViewport
    if (!vv) return
    const on = () => {
      // Not a keyboard: pinched in, or a browser bar sliding away.
      const keyboard = vv.scale === 1 && window.innerHeight - vv.height > 120
      // In percent, so App Options → Scale, which zooms the overlay, cancels out.
      const share = (px: number) => `${(px / window.innerHeight) * 100}%`
      setArea(keyboard ? { top: share(vv.offsetTop), height: share(vv.height), bottom: 'auto' } : {})
    }
    on()
    vv.addEventListener('resize', on)
    vv.addEventListener('scroll', on)
    return () => {
      vv.removeEventListener('resize', on)
      vv.removeEventListener('scroll', on)
    }
  }, [])

  return area
}
