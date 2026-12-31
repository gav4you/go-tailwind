---
id: 135
question: Should go4wind check report a page that keeps people from making it larger, as with user-scalable=no?
status: closed
reach: 2
impact: 3
effort: 1
from: Q134: 21 of 921 projects have user-scalable=no or a maximum-scale below 2 in the tag viewport
opened: 2026-12-30
distinct: Q134 is about pages without the tag, this one about pages whose tag takes something away from the people who use them
closed: 2026-12-30
because: answered
decision: drop
outcome: No. 21 of 921 public projects do it, some of them on purpose, and Lighthouse and axe report it on every page by default. It has nothing to do with classes, and Safari on an iPhone lets people make the page larger all the same.
reopen: Somebody asks for it, or go4wind check gets a rule that looks at the whole head of a page anyway.
---

## Measured

- **21 of 921 projects have it,** 19 of them outside of tests and skeletons: `user-scalable=no`, or a `maximum-scale` below 2. That is 2%, where 19% of the sites for phones do it on the web (S440).
- **Some mean it:** a piano to play with the fingers, a reader inside an app for iPhones, an editor that moves its own page, and a framework for apps on phones.
- **It is rarely there because of an iPhone that zooms in at fields** (Q136). Of the 15 projects whose whole pages have it, 5 have a field that would be zoomed to.

## Reported

- MDN: it "prevents people experiencing low vision conditions from being able to read and understand page content" (S421). Vercel's rules for interfaces have it as something never to do (S436).
- axe reports it by default, as moderate, and so does Lighthouse, which wants a `maximum-scale` of 5 or more (S439).
- Safari on an iPhone passes over it for the fingers of the person, and only goes by it when it would zoom in by itself (S428).

## Opinion

**Drop it.** It is a mistake where nobody means it, but one that every audit of a page names already, and few projects have it. go4wind would add nothing but one more place that says so, in a tool that people run for their classes.
