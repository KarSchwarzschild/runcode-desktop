// 栅格生图专用单实例只读查看 host：同步占用、ownerToken 互斥；不接普通文件预览。
import {
  createContext, useCallback, useContext, useEffect, useMemo, useRef, useState,
  type ReactNode,
} from 'react'
import { openArtifact, releaseArtifact, type ArtifactReference, type ImageGenerationArtifact } from '@/core/bridge'

export type GeneratedImageViewerTarget = {
  sessionId: string
  sessionGeneration: string
  toolUseId: string
  image: ImageGenerationArtifact
  alt: string
}

type OpenHandle = { ownerToken: string }

type ViewerState = {
  active: boolean
  suspended: boolean
  target: GeneratedImageViewerTarget | null
  ownerToken: string | null
  artifact: ArtifactReference | null
  trigger: HTMLElement | null
}

type Api = {
  active: boolean
  suspended: boolean
  target: GeneratedImageViewerTarget | null
  artifact: ArtifactReference | null
  tryOpen: (target: GeneratedImageViewerTarget, trigger: HTMLElement | null) => OpenHandle | null
  requestClose: () => void
  closeIfCurrent: (ownerToken: string) => void
}

const Ctx = createContext<Api | null>(null)

let tokenSeq = 0
const nextToken = () => `giv-${++tokenSeq}-${Date.now()}`

export function GeneratedImageViewerProvider({
  suspended = false,
  children,
}: {
  suspended?: boolean
  children: ReactNode
}) {
  const [state, setState] = useState<ViewerState>({
    active: false, suspended: false, target: null, ownerToken: null,
    artifact: null, trigger: null,
  })
  const ownerRef = useRef<string | null>(null)
  const artifactRef = useRef<ArtifactReference | null>(null)
  const triggerRef = useRef<HTMLElement | null>(null)

  const releaseCurrent = useCallback(() => {
    const art = artifactRef.current
    artifactRef.current = null
    if (art?.reference) void releaseArtifact(art.reference).catch(() => {})
  }, [])

  const hardClose = useCallback(() => {
    const trigger = triggerRef.current
    releaseCurrent()
    ownerRef.current = null
    triggerRef.current = null
    setState({
      active: false, suspended: false, target: null, ownerToken: null,
      artifact: null, trigger: null,
    })
    requestAnimationFrame(() => {
      if (trigger && document.contains(trigger)) trigger.focus()
    })
  }, [releaseCurrent])

  const tryOpen = useCallback((target: GeneratedImageViewerTarget, trigger: HTMLElement | null): OpenHandle | null => {
    // 同步占用：打开中的 RPC 也算已占用。同一时刻只允许一个只读大图。
    if (ownerRef.current) return null
    const ownerToken = nextToken()
    ownerRef.current = ownerToken
    triggerRef.current = trigger
    setState({
      active: true, suspended: false, target, ownerToken,
      artifact: null, trigger,
    })
    void openArtifact(target.sessionId, target.image.path)
      .then((artifact) => {
        if (ownerRef.current !== ownerToken) {
          void releaseArtifact(artifact.reference).catch(() => {})
          return
        }
        if (target.sessionGeneration && artifact.generation && artifact.generation !== target.sessionGeneration) {
          void releaseArtifact(artifact.reference).catch(() => {})
          hardClose()
          return
        }
        artifactRef.current = artifact
        setState((s) => (s.ownerToken === ownerToken ? { ...s, artifact } : s))
      })
      .catch(() => {
        if (ownerRef.current === ownerToken) hardClose()
      })
    return { ownerToken }
  }, [hardClose])

  const requestClose = useCallback(() => {
    if (!ownerRef.current) return
    hardClose()
  }, [hardClose])

  const closeIfCurrent = useCallback((ownerToken: string) => {
    if (ownerRef.current !== ownerToken) return
    hardClose()
  }, [hardClose])

  useEffect(() => {
    setState((s) => (s.active ? { ...s, suspended } : s))
  }, [suspended])

  useEffect(() => () => { releaseCurrent(); ownerRef.current = null }, [releaseCurrent])

  const api = useMemo<Api>(() => ({
    active: state.active,
    suspended: state.suspended || suspended,
    target: state.target,
    artifact: state.artifact,
    tryOpen,
    requestClose,
    closeIfCurrent,
  }), [state, suspended, tryOpen, requestClose, closeIfCurrent])

  return <Ctx.Provider value={api}>{children}</Ctx.Provider>
}

export function useGeneratedImageViewer(): Api {
  const ctx = useContext(Ctx)
  if (!ctx) throw new Error('useGeneratedImageViewer requires GeneratedImageViewerProvider')
  return ctx
}

/** 可选：预览卡在无 Provider 时静默跳过（开发画廊）。 */
export function useGeneratedImageViewerOptional(): Api | null {
  return useContext(Ctx)
}
