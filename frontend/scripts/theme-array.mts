import assert from 'node:assert/strict'
import { findPostByLink, postBaseUrl, postUrl } from '../src/helpers/postUrl.ts'
import { newThemeRow, optionIndex } from '../src/views/theme/components/themeArray.ts'

const fields = [
  { name: 'headline', type: 'input' },
  { name: 'destination', type: 'input', card: 'post', value: '/post/first/' },
  { name: 'count', type: 'select', value: 0 },
  { name: 'visible', type: 'toggle', value: false },
  { name: 'pinned', type: 'switch' },
  { name: 'description', type: 'textarea' },
  { name: 'cover', type: 'picture-upload' },
]
const row = newThemeRow(fields)
assert.deepEqual(row, {
  headline: '', destination: '/post/first/', count: 0, visible: false, pinned: false,
  description: '', cover: '',
})
row.destination = ''
assert.equal(newThemeRow(fields).destination, '/post/first/')
assert.deepEqual(newThemeRow([{ name: 'label', type: 'input' }]), { label: '' })

const options = [0, false, '', '0', 2].map((value) => ({ value }))
for (const [index, option] of options.entries()) {
  assert.equal(optionIndex(options, option.value), String(index))
}
assert.equal(optionIndex(options, '2'), '4')
assert.equal(optionIndex(options, 'false'), '1')
assert.equal(optionIndex(options, 'missing'), '')
console.log('主题列表默认值、独立新行和选项类型检查通过')

const posts = [
  { link: 'https://example.org/post/story/', title: '山野手记' },
  { link: 'https://example.org/notes/', title: '短网址文章' },
]
assert.equal(findPostByLink(posts, 'https://example.org/post/story')?.title, '山野手记')
assert.equal(findPostByLink(posts, '/post/story/'), posts[0])
assert.equal(findPostByLink(posts, '/notes'), posts[1])
assert.equal(findPostByLink(posts, 'https://other.example/post/story/'), undefined)
assert.equal(findPostByLink(posts, '/unknown/'), undefined)
assert.equal(findPostByLink(posts, ''), undefined)
console.log('文章标题回显与外站链接隔离检查通过')

const platform = 'https://example.github.io'
const base = postBaseUrl('https://example.org', 'alias.example.org', platform)
assert.equal(findPostByLink(posts, postUrl(base, 'post', 'story')), posts[0])
assert.equal(postBaseUrl('', 'example.org', platform), 'https://example.org')
assert.equal(postBaseUrl(undefined, '', platform), platform)
assert.equal(postBaseUrl('', '', 'example.org/blog'), 'https://example.org/blog')
assert.equal(postBaseUrl('', '', ''), '')
