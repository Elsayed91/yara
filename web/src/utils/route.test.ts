import { describe, it, expect } from 'vitest';
import { viewToHash, hashToView } from './route';

describe('viewToHash', () => {
  it('projects → #/', () => {
    expect(viewToHash({ page: 'projects' })).toBe('#/');
  });
  it('projects with expanded project → #/projects/<p>', () => {
    expect(viewToHash({ page: 'projects', expandProject: 'pact' })).toBe('#/projects/pact');
  });
  it('loop → #/loop/<id>', () => {
    expect(viewToHash({ page: 'loop', loopId: 'superset-workflow' })).toBe(
      '#/loop/superset-workflow',
    );
  });
});

describe('hashToView', () => {
  it('empty hash → projects (so a bare load lands on the project list)', () => {
    expect(hashToView('')).toEqual({ page: 'projects' });
  });
  it('#/ → projects', () => {
    expect(hashToView('#/')).toEqual({ page: 'projects' });
  });
  it('#/loop/<id> → loop view (this is what reload must restore)', () => {
    expect(hashToView('#/loop/superset-workflow')).toEqual({
      page: 'loop',
      loopId: 'superset-workflow',
    });
  });
  it('#/projects/<p> → projects with that project expanded', () => {
    expect(hashToView('#/projects/pact')).toEqual({ page: 'projects', expandProject: 'pact' });
  });
  it('garbage → projects (never throws)', () => {
    expect(hashToView('#/nonsense/x/y')).toEqual({ page: 'projects' });
  });
});

describe('round-trip', () => {
  it('survives ids that need URL-encoding', () => {
    const h = viewToHash({ page: 'loop', loopId: 'feat/a b' });
    expect(hashToView(h)).toEqual({ page: 'loop', loopId: 'feat/a b' });
  });
});
