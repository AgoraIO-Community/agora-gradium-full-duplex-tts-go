'use client'

import { useEffect, useMemo, useRef } from 'react'

import { FALLBACK_SPEAKER_LABEL, parseSpeakerSegments } from '@/lib/speaker-tags'

type TranscriptMessage = {
  turn_id?: string | number
  uid: number
  text?: string
  createdAt?: number
}

type QuickstartTranscriptPanelProps = {
  messageList: TranscriptMessage[]
  currentInProgressMessage: TranscriptMessage | null
  agentUID: string
  /** Two-voice speaker names, first speaker first. */
  speakers?: string[]
}

function formatMessageTime(createdAt?: number) {
  if (!createdAt) return null
  return new Intl.DateTimeFormat(undefined, {
    hour: 'numeric',
    minute: '2-digit',
  }).format(new Date(createdAt))
}

export function QuickstartTranscriptPanel({
  messageList,
  currentInProgressMessage,
  agentUID,
  speakers = [],
}: QuickstartTranscriptPanelProps) {
  const scrollRef = useRef<HTMLDivElement>(null)
  const messages = useMemo(
    () => (currentInProgressMessage ? [...messageList, currentInProgressMessage] : messageList),
    [currentInProgressMessage, messageList],
  )

  useEffect(() => {
    const node = scrollRef.current
    if (!node) return
    node.scrollTop = node.scrollHeight
  })

  return (
    <section
      className="flex h-full min-h-0 w-full flex-col overflow-hidden rounded-2xl border border-border bg-card/20"
      aria-label="Transcription panel"
    >
      <div className="flex h-14 shrink-0 items-center justify-between border-b border-border px-4">
        <div>
          <h2 className="text-sm font-semibold text-foreground">Transcript</h2>
          <p className="text-xs text-muted-foreground">Live voice turns</p>
        </div>
      </div>

      <div ref={scrollRef} className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-4 py-4">
        {messages.length === 0 ? (
          <div className="flex h-full items-center justify-center text-center text-sm text-muted-foreground">
            Start speaking to see the live transcript here.
          </div>
        ) : (
          messages.map((message, index) => {
            const isAgent = String(message.uid) === agentUID
            const text = message.text?.trim()
            const time = formatMessageTime(message.createdAt)
            const key = `${message.turn_id ?? message.uid}-${index}`

            if (isAgent) {
              // Agent text carries {Name} tags; show one labelled bubble per speaker.
              const segments = parseSpeakerSegments(text ?? '', speakers)
              const shown = (
                segments.length > 0 ? segments : [{ speaker: speakers[0] || FALLBACK_SPEAKER_LABEL, text: '...' }]
              ).map((segment, segmentIndex) => ({
                ...segment,
                id: `${key}-${segmentIndex}`,
                first: segmentIndex === 0,
              }))
              return (
                <article key={key} className="flex flex-col items-start gap-2">
                  {shown.map((segment) => (
                    <div key={segment.id} className="flex max-w-full flex-col items-start">
                      <div className="mb-1 flex items-center gap-2 px-1 text-xs font-semibold text-muted-foreground">
                        <span>{segment.speaker}</span>
                        {time && segment.first ? <span className="font-normal">{time}</span> : null}
                      </div>
                      <div className="max-w-full whitespace-pre-wrap rounded-xl border border-[#2f2f2f] bg-[#212121] px-3 py-2 text-sm leading-6 text-[#e7e7e7]">
                        {segment.text}
                      </div>
                    </div>
                  ))}
                </article>
              )
            }

            return (
              <article key={key} className="flex flex-col items-end">
                <div className="mb-1 flex items-center gap-2 px-1 text-xs font-semibold text-muted-foreground">
                  <span>You</span>
                  {time ? <span className="font-normal">{time}</span> : null}
                </div>
                <div className="max-w-full whitespace-pre-wrap rounded-xl border border-[#d7d7d7] bg-[#fdfcfb] px-3 py-2 text-sm leading-6 text-black">
                  {text || '...'}
                </div>
              </article>
            )
          })
        )}
      </div>
    </section>
  )
}
