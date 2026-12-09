---
name: TimeKeepr
description: A calm, compact, form-like business UI for hours and kilometers, in ink blue on cool paper grays.
colors:
  bg-light: "#eef1f6"
  surface-light: "#f8f9fc"
  surface-raised-light: "#ffffff"
  border-light: "#7a86a2"
  text-light: "#14213d"
  text-muted-light: "#46526b"
  accent-light: "#1d3f8f"
  accent-contrast-light: "#ffffff"
  focus-light: "#1b45c9"
  success-light: "#17623a"
  warning-light: "#805300"
  danger-light: "#b3261e"
  info-light: "#1d5ba3"
  bg-dark: "#0d1424"
  surface-dark: "#131c31"
  surface-raised-dark: "#1a2540"
  border-dark: "#6d7c9e"
  text-dark: "#e6ebf5"
  text-muted-dark: "#a5b0c7"
  accent-dark: "#93b3ff"
  accent-contrast-dark: "#0b1530"
  focus-dark: "#a8c1ff"
  success-dark: "#5fd08a"
  warning-dark: "#f0b954"
  danger-dark: "#ff8f86"
  info-dark: "#80b7f6"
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
    fontWeight: 400
    lineHeight: 1.5
rounded:
  sm: "6px"
  md: "8px"
spacing:
  sm: "8px"
  md: "16px"
  lg: "24px"
components:
  button-segment:
    backgroundColor: "{colors.surface-light}"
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

TimeKeepr is a tool people operate, so the interface reads like the form a careful bookkeeper would trust: pale cool paper, ink-blue type and rules, and numbers set in tabular figures so columns always line up. The world lends type, palette, density and one signature move; it never lends the layout or the controls, which stay standard web components. Calm, compact and exact, never decorative.

Signature move: a heavy ink-blue top rule above the header, like the printed band at the head of a return form, with ruled boxes below it for every block of content. Totals, when they arrive, sit in boxed value cells with tabular numerals.

The scene: a sole proprietor at a desk or on a phone right after a meeting, in office light or at night, who wants to enter hours in seconds. Both themes are first class and follow the system by default.

## Colors

Restrained: cool paper neutrals tinted toward the accent hue, one ink-blue accent for primary actions, the current location and selection. Status colors carry meaning only and never stand alone (always with text or an icon). All values live in `web/src/styles/tokens.css` as semantic tokens for both themes.

- **Paper** (`bg`): the page ground. **Panel** (`surface`, `surface-raised`): working areas, one step lighter than the ground in light and one step lighter in dark.
- **Ink** (`text`, `text-muted`): body and secondary text, both at least 4.5:1 on every ground.
- **Ink Blue** (`accent`): the single accent. `accent-contrast` is the text on it. In dark theme the accent flips to a light periwinkle so it stays readable.
- **Rule** (`border`): boundaries of controls and panels, at least 3:1 against the grounds.
- **Status** (`success`, `warning`, `danger`, `info`) and **Series** (`chart-1` … `chart-6`): reserved for state and data.

Do not use pure black or white as grounds, and no gradients.

## Typography

One system sans stack, no downloaded fonts. Body 15px, labels 13px, page title 24px at weight 650; a tight 1.125–1.2 scale. Numerals are tabular everywhere (`font-variant-numeric: tabular-nums`) so figures align in columns. Prose stays under 75ch. Dutch labels run longer than English, so controls size to their content and wrap rather than truncate.

## Layout

A top bar (brand, primary navigation, theme and language controls) over one main region and a footer. Content sits on a 4px rhythm with 16px gutters on phones and 24px from 640px up. At 360px the controls wrap beneath the brand; nothing scrolls horizontally. Structure changes at breakpoints; type stays on a fixed rem scale.

## Elevation & Depth

Flat. Depth is a 1px rule, never a shadow. Panels are raised by tone, not by blur.

## Shapes

Small, consistent radii: 6px for controls, 8px for panels. Segmented controls share one outer radius and are divided by hairline rules.

## Components

- **Segmented radio group** (theme, language): native radio inputs in a `fieldset` with a `legend`, drawn as a joined segmented control. Selected = ink-blue fill with contrast text and weight 600; focus = a 2px focus-colored ring inside the segment.
- **Navigation link**: plain text with a rule-colored border on hover; the current page fills with the accent.
- **Panel**: raised surface, 1px rule border, 8px radius, used for each block of content.
- **Skip link**: first focusable element; hidden off-screen until focused, then an accent button.
- **Focus**: every control shows a 2px `focus` outline with 2px offset, in both themes.

## Do's and Don'ts

- Do keep numbers in tabular figures and right-aligned in tables.
- Do keep one accent; let status colors appear only where they mean something.
- Do pair every status color with text or an icon.
- Don't add shadows, gradients, glass, or decorative motion. Motion only conveys state, and it stops under `prefers-reduced-motion: reduce`.
- Don't load fonts, scripts, styles or images from another origin.
- Don't invent figures: demonstration data is synthetic and labeled as such.
