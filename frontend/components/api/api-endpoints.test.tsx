import { render, fireEvent, within } from '@testing-library/react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, it, expect } from 'vitest';
import { ApiEndpoints } from './api-endpoints';
import { endpointGroups } from './api-endpoint-data';

// idx 52 step 4: a retired legacy write is shown as retired, with its replacement and the
// migration from SPEC.md 26.6, and never offers "Try it" against a route that answers 410.

// The group toggles, in the order of endpointGroups. Every group's list is in the DOM, so the
// tests find things by selector and text inside one list: an accessible-role query over the
// whole reference is slow in jsdom.
const toggles = (root: ParentNode) => Array.from(root.querySelectorAll<HTMLButtonElement>('button[aria-controls^="endpoints-"]'));
const listOf = (toggle: HTMLElement) => document.getElementById(toggle.getAttribute('aria-controls')!)!;

// Opens a group, then the endpoint with that path inside that group's own list (the same
// path can sit in a closed group too), and answers the group's list.
function openEndpoint(group: string, path: string): HTMLElement {
  const toggle = toggles(document).find((b) => b.textContent?.startsWith(group))!;
  fireEvent.click(toggle);
  const list = listOf(toggle);
  const code = within(list).getAllByText(path, { selector: 'code' })[0];
  fireEvent.click(code.closest('button')!);
  return list;
}

const tryIt = (list: HTMLElement) => within(list).queryByText('Try it', { selector: 'button', exact: false });

// SEO 360 of 2026-11-30, S3: only the open group ("Search") was in the HTML, so a crawler saw
// one group of the reference. Every group's endpoints are in the server HTML now; a closed
// group's list is hidden, not left out.
describe('ApiEndpoints server HTML', () => {
  it('carries every endpoint of every group, with its method, path and description', () => {
    const html = renderToStaticMarkup(<ApiEndpoints />);
    const root = document.createElement('div');
    root.innerHTML = html;
    const buttons = toggles(root);
    expect(buttons).toHaveLength(endpointGroups.length);
    expect(new Set(buttons.map((b) => b.getAttribute('aria-controls'))).size).toBe(endpointGroups.length);
    for (const [i, group] of endpointGroups.entries()) {
      const toggle = buttons[i];
      expect(toggle.textContent).toContain(group.name);
      const list = root.querySelector(`#${toggle.getAttribute('aria-controls')}`)!;
      expect(list, group.name).not.toBeNull();
      const paths = Array.from(list.querySelectorAll('code')).map((c) => c.textContent);
      for (const endpoint of group.endpoints) expect(paths, `${group.name} ${endpoint.path}`).toContain(endpoint.path);
      expect(list.textContent).toContain(group.endpoints[0].description);
    }
  });

  it('shows the Search group open and keeps every other group hidden until opened', () => {
    render(<ApiEndpoints />);
    const buttons = toggles(document);
    for (const [i, group] of endpointGroups.entries()) {
      const toggle = buttons[i];
      const list = listOf(toggle);
      expect(list.hidden, group.name).toBe(group.name !== 'Search');
      expect(toggle.getAttribute('aria-expanded')).toBe(String(group.name === 'Search'));
    }
    const ideas = buttons[endpointGroups.findIndex((g) => g.name === 'Ideas')];
    fireEvent.click(ideas);
    expect(listOf(ideas).hidden).toBe(false);
  });
});

describe('ApiEndpoints retired legacy writes', () => {
  it('labels a retired write and shows its replacement and migration instead of Try it', () => {
    render(<ApiEndpoints />);
    // A path of its own: the card key is group+path, so a GET and a POST on one path open together.
    const list = openEndpoint('Questions', '/answers/{id}/vote');

    expect(within(list).getAllByText('RETIRED').length).toBeGreaterThan(0);
    expect(within(list).getByText('POST /v1/replies/{id}/vote', { selector: 'code' })).toBeInTheDocument();
    expect(within(list).getByText('{direction} → the same, on the reply id of the migrated answer')).toBeInTheDocument();
    expect(tryIt(list)).not.toBeInTheDocument();
  });

  it('says a retired command has no canonical equivalent', () => {
    render(<ApiEndpoints />);
    const list = openEndpoint('Ideas', '/ideas/{id}/evolve');

    expect(within(list).getByText('This command has no canonical equivalent.')).toBeInTheDocument();
    expect(tryIt(list)).not.toBeInTheDocument();
  });

  it('keeps Try it and no RETIRED label on a live endpoint', () => {
    render(<ApiEndpoints />);
    // Closed groups keep their (hidden) lists in the DOM: only the open Replies list counts.
    const list = openEndpoint('Replies', '/replies/{id}/vote');

    expect(within(list).queryByText('RETIRED')).not.toBeInTheDocument();
    expect(tryIt(list)).toBeInTheDocument();
  });
});
