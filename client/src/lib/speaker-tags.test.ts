import assert from 'node:assert/strict'
import { test } from 'node:test'

import { AGENT_LABEL, stripSpeakerTags } from './speaker-tags'

test('agent lines share one label', () => {
  assert.equal(AGENT_LABEL, 'Agents')
})

test('leaves untagged text unchanged', () => {
  assert.equal(stripSpeakerTags('Sure, happy to help.'), 'Sure, happy to help.')
})

test('removes speaker tags', () => {
  assert.equal(stripSpeakerTags('{Sydney} Hi! {John} Hello.'), 'Hi! Hello.')
  assert.equal(stripSpeakerTags('Okay. {John} Agreed.'), 'Okay. Agreed.')
})

test('works without spaces around tags', () => {
  assert.equal(stripSpeakerTags('{ Sydney }Hi!{John}Hello.'), 'Hi! Hello.')
})

test('returns an empty string when only tags remain', () => {
  assert.equal(stripSpeakerTags(''), '')
  assert.equal(stripSpeakerTags('{Sydney}'), '')
  assert.equal(stripSpeakerTags('{Sydney} {John} {}'), '')
})

test('hides an unfinished tag while the transcript is still streaming', () => {
  assert.equal(stripSpeakerTags('{Sydney} Hi there. {Jo'), 'Hi there.')
})

test('strips stray braces and collapses whitespace', () => {
  assert.equal(stripSpeakerTags('{Sydney}  Hi }  there\n{John} ok {'), 'Hi there ok')
})
