---
name: TimeKeepr
description: A flat, tight, business-appropriate UI in slate and sky, with GitHub-style grays in dark mode.
colors:
  bg-light: "#f8fafc"
  surface-light: "#f1f5f9"
  surface-raised-light: "#ffffff"
  border-light: "#7c8ba1"
  border-subtle-light: "#cbd5e1"
  text-light: "#0f172a"
  text-muted-light: "#475569"
  accent-light: "#0369a1"
  accent-contrast-light: "#ffffff"
  focus-light: "#0284c7"
  shell-light: "#0f172a"
  shell-text-light: "#e2e8f0"
  bg-dark: "#0d1117"
  surface-dark: "#161b22"
  surface-raised-dark: "#1c2128"
  border-dark: "#6e7681"
  border-subtle-dark: "#30363d"
  text-dark: "#e6edf3"
  text-muted-dark: "#9198a1"
  accent-dark: "#58a6ff"
  accent-contrast-dark: "#0d1117"
  shell-dark: "#010409"
  shell-text-dark: "#e6edf3"
typography:
  body:
    fontFamily: "ui-sans-serif, system-ui, -apple-system, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 400
    lineHeight: 1.5
  heading:
    fontFamily: "ui-sans-serif, system-ui, -apple-system, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "1.5rem"
    fontWeight: 650
    lineHeight: 1.2
    letterSpacing: "-0.01em"
  label:
    fontFamily: "ui-sans-serif, system-ui, -apple-system, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
    fontSize: "0.8125rem"
    fontWeight: 600
    lineHeight: 1.5
rounded:
  sm: "2px"
  md: "4px"
spacing:
  sm: "8px"
  md: "16px"
  lg: "24px"
components:
  button-segment:
    backgroundColor: "{colors.surface-raised-light}"
    textColor: "{colors.text-light}"
    rounded: "{rounded.sm}"
    padding: "5px 12px"
  button-segment-selected:
    backgroundColor: "{colors.accent-light}"
    textColor: "{colors.accent-contrast-light}"
  panel:
    backgroundColor: "{colors.surface-raised-light}"
    textColor: "{colors.text-light}"
    rounded: "{rounded.md}"
    padding: "16px 20px 20px"
---

# Design System: TimeKeepr

## Overview

**Creative North Star: "The Return Form"**

TimeKeepr is a tool people operate, so it follows the look the maintainer prefers for business software: a dark slate top bar over a pale slate page, white bordered panels, sky-blue actions, flat surfaces and tight 2–4px corners. Dark mode takes GitHub's dark grays (canvas, subtle, overlay) so it has real depth between layers. Numbers are set in tabular figures so columns line up. Calm, compact and exact, never decorative. This direction was set by the maintainer, not rolled.

Signature move: the dark shell bar carries brand, navigation and one Account menu (theme, language, log out), as a disclosure menu; everything below it is plain ruled panels.

The scene: a sole proprietor at a desk or on a phone right after a meeting, in office light or at night, who wants to enter hours in seconds. Both themes are first class and follow the system by default.

## Colors

Restrained: slate neutrals in light and GitHub grays in dark, one sky-blue accent for primary actions, the current location and selection. Status colors carry meaning only and never stand alone (always with text or an icon). All values live in `web/src/styles/tokens.css` as semantic tokens for both themes.

- **Page** (`bg`) and **Panel** (`surface`, `surface-raised`): in dark mode three grays step up from canvas to subtle to overlay; in light the raised panel is white on a slate page.
- **Shell** (`shell`, `shell-text`, `shell-hover`, `shell-active`, `shell-border`): the top bar, dark in both themes.
- **Ink** (`text`, `text-muted`): body and secondary text, both at least 4.5:1 on every ground.
- **Sky** (`accent`): the single accent. `accent-contrast` is the text on it. In dark theme it becomes GitHub's light blue.
- **Rule** (`border`): boundaries of controls, at least 3:1 against the grounds. `border-subtle` draws panel and section lines, which carry no meaning on their own.
- **Status** (`success`, `warning`, `danger`, `info`) and **Series** (`chart-1` … `chart-6`): reserved for state and data.

Do not use pure black or white as grounds, and no gradients.

## Typography

One system sans stack, no downloaded fonts. Body 15px, labels 13px, page title 24px at weight 650; a tight 1.125–1.2 scale. Numerals are tabular everywhere (`font-variant-numeric: tabular-nums`) so figures align in columns. Prose stays under 75ch. Dutch labels run longer than English, so controls size to their content and wrap rather than truncate.

## Layout

A dark top bar (brand, organization, primary navigation, one Account menu) over one main region and a footer. Content sits on a 4px rhythm with 16px gutters on phones and 24px from 640px up. At 360px the header has two rows: brand, organization and the Account menu (icon only), then the daily destinations and a More menu for Reports, Customers, Projects and Settings; menus stay inside the viewport and nothing scrolls horizontally. Structure changes at breakpoints; type stays on a fixed rem scale.

## Elevation & Depth

Flat. Depth is a 1px rule and a tone step, never a shadow.

## Shapes

Tight, consistent radii: 2px for controls, 4px for panels and menus. Segmented controls share one outer radius and are divided by hairline rules.

## Components

- **Account menu**: a `details` disclosure in the shell bar. Its panel holds the theme and language groups and Log out (signed out it is labelled Settings), closes on Escape (focus returns to the button), on a click outside and when focus leaves it.
- **Segmented radio group** (theme, language): native radio inputs in a `fieldset` with a `legend`, drawn as a joined segmented control. Selected = sky fill with contrast text and weight 600; focus = a 2px focus-colored ring inside the segment.
- **Navigation link**: light text on the shell; hover and the current page use a lighter shell step; below 640px, Reports, Customers, Projects and Settings sit in a More disclosure.
- **Report tables**: a totals table and a group table in plain ruled panels; below 640px they turn into labeled rows.
- **Toast**: up to three in the status region, newest last; each pauses while hovered or focused and has a dismiss button. Undo actions stay until dismissed or timed out.
- **Required fields**: forms mark optional fields with '(optional)'; a note above the fields says the rest are required.
- **Panel**: raised surface, 1px subtle border, 4px radius, used for each block of content.
- **Skip link**: first focusable element; hidden off-screen until focused, then an accent button.
- **Focus**: every control shows a 2px `focus` outline with 2px offset, in both themes.

## Do's and Don'ts

- Do keep numbers in tabular figures and right-aligned in tables.
- Do keep one accent; let status colors appear only where they mean something.
- Do pair every status color with text or an icon.
- Don't add shadows, gradients, glass, or decorative motion. Motion only conveys state, and it stops under `prefers-reduced-motion: reduce`.
- Don't load fonts, scripts, styles or images from another origin.
- Don't invent figures: demonstration data is synthetic and labeled as such.
