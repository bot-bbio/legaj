import '@testing-library/jest-dom/vitest';

// jsdom has no layout, so it has no scrollIntoView; Settings scrolls to the
// part a link names (R112). A test that checks the scroll puts its own here.
Element.prototype.scrollIntoView = () => {};
