/**
 * Two-voice transcript parsing.
 *
 * With Gradium two-voice TTS, the LLM writes each speaker's name in braces
 * before their words, for example `{Harper} Hi! {Nolan} Hello.` The agent
 * transcript carries that text as written, so the client splits it into one
 * segment per speaker and shows the name as a label instead of the braces.
 */

export interface SpeakerSegment {
  /** Speaker name taken from the `{Name}` tag. */
  speaker: string
  /** The words spoken by that speaker, without tags or braces. */
  text: string
}

/** Label used for untagged text when the speaker names are not known. */
export const FALLBACK_SPEAKER_LABEL = 'Agent'

// A complete tag: `{Name}` with no braces or line breaks inside.
const TAG_PATTERN = /\{([^{}\r\n]*)\}/g
// An unfinished tag at the end of a streaming transcript, such as `{Har`.
const TRAILING_PARTIAL_TAG = /\{[^{}\r\n]*$/
const STRAY_BRACES = /[{}]/g

function cleanText(text: string): string {
  return text.replace(STRAY_BRACES, '').replace(/\s+/g, ' ').trim()
}

/**
 * Splits tagged agent text into speaker segments.
 *
 * - Text before the first tag belongs to the first speaker (`speakers[0]`),
 *   because every reply starts with the first speaker.
 * - Consecutive segments for the same speaker are merged.
 * - Empty segments, empty tags and an unfinished trailing tag are dropped.
 * - Returns an empty array when there is no text to show.
 */
export function parseSpeakerSegments(text: string, speakers: readonly string[] = []): SpeakerSegment[] {
  const firstSpeaker = speakers[0]?.trim() || FALLBACK_SPEAKER_LABEL
  const source = text.replace(TRAILING_PARTIAL_TAG, '')
  const segments: SpeakerSegment[] = []

  const push = (speaker: string, raw: string) => {
    const words = cleanText(raw)
    if (!words) return
    const last = segments[segments.length - 1]
    if (last && last.speaker === speaker) {
      last.text = `${last.text} ${words}`
    } else {
      segments.push({ speaker, text: words })
    }
  }

  let speaker = firstSpeaker
  let cursor = 0
  for (const match of source.matchAll(TAG_PATTERN)) {
    push(speaker, source.slice(cursor, match.index))
    const name = match[1].trim()
    if (name) speaker = name
    cursor = (match.index ?? 0) + match[0].length
  }
  push(speaker, source.slice(cursor))

  return segments
}
