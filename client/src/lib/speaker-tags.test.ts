import assert from 'node:assert/strict'
import { test } from 'node:test'

import { FALLBACK_SPEAKER_LABEL, parseSpeakerSegments } from './speaker-tags'

const SPEAKERS = ['Sydney', 'John']

test('splits tagged text into one segment per speaker', () => {
  assert.deepEqual(parseSpeakerSegments('{Sydney} Hi! {John} Hello.', SPEAKERS), [
    { speaker: 'Sydney', text: 'Hi!' },
    { speaker: 'John', text: 'Hello.' },
  ])
})

test('untagged text belongs to the first speaker', () => {
  assert.deepEqual(parseSpeakerSegments('Sure, happy to help.', SPEAKERS), [
    { speaker: 'Sydney', text: 'Sure, happy to help.' },
  ])
  assert.deepEqual(parseSpeakerSegments('Okay. {John} Agreed.', SPEAKERS), [
    { speaker: 'Sydney', text: 'Okay.' },
    { speaker: 'John', text: 'Agreed.' },
  ])
})

test('falls back to a generic label when no speakers are known', () => {
  assert.deepEqual(parseSpeakerSegments('Hello there.'), [{ speaker: FALLBACK_SPEAKER_LABEL, text: 'Hello there.' }])
  assert.deepEqual(parseSpeakerSegments('{John} Hi.'), [{ speaker: 'John', text: 'Hi.' }])
})

test('works without spaces around tags and trims names', () => {
  assert.deepEqual(parseSpeakerSegments('{ Sydney }Hi!{John}Hello.', SPEAKERS), [
    { speaker: 'Sydney', text: 'Hi!' },
    { speaker: 'John', text: 'Hello.' },
  ])
})

test('merges consecutive segments from the same speaker', () => {
  assert.deepEqual(parseSpeakerSegments('{Sydney} One. {Sydney} Two. {John} Three.', SPEAKERS), [
    { speaker: 'Sydney', text: 'One. Two.' },
    { speaker: 'John', text: 'Three.' },
  ])
})

test('drops empty segments and empty tags', () => {
  assert.deepEqual(parseSpeakerSegments('{Sydney} {John} Only me. {} still me', SPEAKERS), [
    { speaker: 'John', text: 'Only me. still me' },
  ])
  assert.deepEqual(parseSpeakerSegments('', SPEAKERS), [])
  assert.deepEqual(parseSpeakerSegments('{Sydney}', SPEAKERS), [])
})

test('hides an unfinished tag while the transcript is still streaming', () => {
  assert.deepEqual(parseSpeakerSegments('{Sydney} Hi there. {Nol', SPEAKERS), [
    { speaker: 'Sydney', text: 'Hi there.' },
  ])
})

test('strips stray braces and collapses whitespace', () => {
  assert.deepEqual(parseSpeakerSegments('{Sydney}  Hi }  there\n{John} ok {', SPEAKERS), [
    { speaker: 'Sydney', text: 'Hi there' },
    { speaker: 'John', text: 'ok' },
  ])
})

test('keeps custom speaker names from the tags', () => {
  assert.deepEqual(parseSpeakerSegments('{Ivy} Hey. {Max} Yo.', ['Ivy', 'Max']), [
    { speaker: 'Ivy', text: 'Hey.' },
    { speaker: 'Max', text: 'Yo.' },
  ])
})
