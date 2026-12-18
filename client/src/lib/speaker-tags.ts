/**
 * Speaker-tag transcript cleanup for Gradium Full-Duplex TTS.
 *
 * With Gradium Full-Duplex TTS, the LLM writes each speaker's name in braces
 * before their words, for example `{Sydney} Hi! {John} Hello.` Gradium uses
 * the tags to switch voices. The agent transcript the client receives does not
 * say which voice spoke, so every agent line is labelled with one shared label,
 * and any `{Name}` tags that do reach the client are removed.
 */

/** Label shown on every agent transcript line. */
export const AGENT_LABEL = 'Agents'

// A complete tag: `{Name}` with no braces or line breaks inside.
const TAG_PATTERN = /\{[^{}\r\n]*\}/g
// An unfinished tag at the end of a streaming transcript, such as `{Har`.
const TRAILING_PARTIAL_TAG = /\{[^{}\r\n]*$/
const STRAY_BRACES = /[{}]/g

/**
 * Removes `{Name}` speaker tags, an unfinished trailing tag and stray braces,
 * then collapses whitespace. Returns an empty string when nothing is left.
 */
export function stripSpeakerTags(text: string): string {
  return text
    .replace(TRAILING_PARTIAL_TAG, '')
    .replace(TAG_PATTERN, ' ')
    .replace(STRAY_BRACES, '')
    .replace(/\s+/g, ' ')
    .trim()
}
