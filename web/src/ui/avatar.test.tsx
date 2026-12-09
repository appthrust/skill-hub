import { expect, test } from 'bun:test'
import { renderToStaticMarkup } from 'react-dom/server'
import { Avatar, initialsOf } from './misc'

test('people get initials; agents and feeds get a glyph so they never read as a person', () => {
  expect(initialsOf('Ada Lovelace')).toBe('AL')
  expect(initialsOf('佐藤 陽菜')).toBe('佐')
  expect(initialsOf('  ')).toBe('?')
  const person = renderToStaticMarkup(<Avatar person={{ name: 'Ada Lovelace', kind: 'person' }} label="Ada Lovelace" />)
  expect(person).toContain('>AL<')
  expect(person).toContain('rounded-full')
  expect(person).toContain('aria-label="Ada Lovelace"')
  const agent = renderToStaticMarkup(<Avatar person={{ name: 'Astra', kind: 'agent' }} />)
  expect(agent).not.toContain('>A<')
  expect(agent).toContain('<svg')
  expect(agent).toContain('aria-hidden="true"')
  const feed = renderToStaticMarkup(<Avatar person={{ name: 'ken-laptop', kind: 'feed' }} label="ken-laptop" />)
  expect(feed).toContain('<svg')
  expect(feed).toContain('role="img"')
})
