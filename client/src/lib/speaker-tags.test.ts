import assert from 'node:assert/strict'
import { test } from 'node:test'

import { FALLBACK_SPEAKER_LABEL, parseSpeakerSegments } from './speaker-tags'

const SPEAKERS = ['Harper', 'Nolan']

test('splits tagged text into one segment per speaker', () => {
  assert.deepEqual(parseSpeakerSegments('{Harper} Hi! {Nolan} Hello.', SPEAKERS), [
    { speaker: 'Harper', text: 'Hi!' },
    { speaker: 'Nolan', text: 'Hello.' },
  ])
})

test('untagged text belongs to the first speaker', () => {
  assert.deepEqual(parseSpeakerSegments('Sure, happy to help.', SPEAKERS), [
    { speaker: 'Harper', text: 'Sure, happy to help.' },
  ])
  assert.deepEqual(parseSpeakerSegments('Okay. {Nolan} Agreed.', SPEAKERS), [
    { speaker: 'Harper', text: 'Okay.' },
    { speaker: 'Nolan', text: 'Agreed.' },
  ])
})

test('falls back to a generic label when no speakers are known', () => {
  assert.deepEqual(parseSpeakerSegments('Hello there.'), [{ speaker: FALLBACK_SPEAKER_LABEL, text: 'Hello there.' }])
  assert.deepEqual(parseSpeakerSegments('{Nolan} Hi.'), [{ speaker: 'Nolan', text: 'Hi.' }])
})

test('works without spaces around tags and trims names', () => {
  assert.deepEqual(parseSpeakerSegments('{ Harper }Hi!{Nolan}Hello.', SPEAKERS), [
    { speaker: 'Harper', text: 'Hi!' },
    { speaker: 'Nolan', text: 'Hello.' },
  ])
})

test('merges consecutive segments from the same speaker', () => {
  assert.deepEqual(parseSpeakerSegments('{Harper} One. {Harper} Two. {Nolan} Three.', SPEAKERS), [
    { speaker: 'Harper', text: 'One. Two.' },
    { speaker: 'Nolan', text: 'Three.' },
  ])
})

test('drops empty segments and empty tags', () => {
  assert.deepEqual(parseSpeakerSegments('{Harper} {Nolan} Only me. {} still me', SPEAKERS), [
    { speaker: 'Nolan', text: 'Only me. still me' },
  ])
  assert.deepEqual(parseSpeakerSegments('', SPEAKERS), [])
  assert.deepEqual(parseSpeakerSegments('{Harper}', SPEAKERS), [])
})

test('hides an unfinished tag while the transcript is still streaming', () => {
  assert.deepEqual(parseSpeakerSegments('{Harper} Hi there. {Nol', SPEAKERS), [
    { speaker: 'Harper', text: 'Hi there.' },
  ])
})

test('strips stray braces and collapses whitespace', () => {
  assert.deepEqual(parseSpeakerSegments('{Harper}  Hi }  there\n{Nolan} ok {', SPEAKERS), [
    { speaker: 'Harper', text: 'Hi there' },
    { speaker: 'Nolan', text: 'ok' },
  ])
})

test('keeps custom speaker names from the tags', () => {
  assert.deepEqual(parseSpeakerSegments('{Ivy} Hey. {Max} Yo.', ['Ivy', 'Max']), [
    { speaker: 'Ivy', text: 'Hey.' },
    { speaker: 'Max', text: 'Yo.' },
  ])
})
