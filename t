 Detailed Findings by Severity                                                                                                     
                  
  P0 — Blocking

  [P0] Light-mode contrast failure on --t-on-surface-variant                                                                        
  - Location: web/src/index.css:214
  - Category: Accessibility / Theming                                                                                               
  - Impact: #555555 on #f8f8f8 yields ~4.0:1 contrast — below WCAG AA's 4.5:1 minimum. Affects all secondary text, labels,
  timestamps, and placeholder-adjacent content in light mode.                                                                       
  - WCAG: 1.4.3 Contrast (Minimum) — Level AA                                                                                       
  - Recommendation: Darken to #4a4a4a (~5.0:1) or #404040 (~5.7:1)
  - Suggested command: /normalize                                                                                                   
                                                                                                                                    
  [P0] Unvirtualized event/task lists                                                                                               
  - Location: web/src/pages/LoopDetailPage.tsx:350-375, ConversationView.tsx                                                        
  - Category: Performance                                                                                                           
  - Impact: Long-running loops can generate 500+ events. All are rendered to DOM simultaneously. @tanstack/react-virtual is already
  installed but unused. On large loops, this causes measurable jank and high memory usage.                                          
  - Recommendation: Virtualize the event list in ConversationView and the task list using the already-installed                     
  @tanstack/react-virtual                                                                                      
  - Suggested command: /optimize                                                                                                    
                                
  ---                                                                                                                               
  P1 — Major                                                                                                                        
  
  [P1] KeyboardHelp overlay lacks focus trap                                                                                        
  - Location: web/src/components/shared/KeyboardHelp.tsx:72
  - Category: Accessibility                                                                                                         
  - Impact: tabIndex={-1} receives programmatic focus, but Tab key moves focus behind the overlay to the page. Users can interact
  with controls behind the overlay.                                                                                                 
  - WCAG: 2.4.3 Focus Order — Level A                                                                                               
  - Recommendation: Implement a focus trap (cycle Tab/Shift+Tab within the dialog), matching the pattern already used in
  ConfirmDialog.tsx:42-68                                                                                                           
  - Suggested command: /harden                                                                                                      
                                                                                                                                    
  [P1] animate-pulse on StatusFooter ignores reduced motion                                                                         
  - Location: web/src/App.tsx:56 — bg-success animate-pulse                                                                         
  - Category: Accessibility                                                                                                         
  - Impact: The green connection dot pulses continuously. The global @media (prefers-reduced-motion: reduce) in index.css:534 covers
   it via animation-duration: 0.01ms !important, but the StatusBadge.tsx:5 running dot also uses animate-pulse without using        
  Tailwind's motion-safe: prefix. Relying solely on the global override is fragile if that rule is ever removed.                    
  - WCAG: 2.3.3 Animation from Interactions — Level AAA                                                         
  - Recommendation: Replace animate-pulse with motion-safe:animate-pulse throughout                                                 
  - Suggested command: /normalize                                                                                                   
                                 
  [P1] Dead dependency: react-router-dom                                                                                            
  - Location: web/package.json:18                                                                                                   
  - Category: Performance        
  - Impact: ~45KB gzipped added to bundle. The app uses manual SPA routing via useState<View> in App.tsx:74. React Router is never  
  imported anywhere.                                                                                                              
  - Recommendation: npm uninstall react-router-dom                                                                                  
  - Suggested command: /optimize                  
                                                                                                                                    
  [P1] Unsafe payload casting throughout
  - Location: LoopDetailPage.tsx:113, GuidanceInput.tsx:57, and throughout event handlers                                           
  - Category: Anti-Pattern (robustness)                                                                                             
  - Impact: evt.payload as { inputTokens: number; ... } with no validation. If the backend shape changes, the UI crashes silently   
  with undefined values or throws. The project already has TypeScript strict mode enabled, but casts bypass it entirely.            
  - Recommendation: Define discriminated union types for event payloads, or add a lightweight validation layer                      
  - Suggested command: /harden                                                                                                      
                                                                                                                                    
  [P1] No Error Boundary around Suspense
  - Location: web/src/App.tsx:141-153                                                                                               
  - Category: Performance / Resilience
  - Impact: ProjectsPage and LoopDetailPage are lazy-loaded via Suspense. If the chunk fails to load (network error), React throws  
  an unrecoverable error that crashes the entire app. No ErrorBoundary wraps the Suspense.                                          
  - Recommendation: Add an ErrorBoundary around the Suspense block with a retry UI                                                  
  - Suggested command: /harden                                                                                                      
                                                                                                                                    
  ---             
  P2 — Minor                                                                                                                        
  
  [P2] Breadcrumb separator visible to screen readers                                                                               
  - Location: web/src/components/layout/Header.tsx:62,69
  - Category: Accessibility                                                                                                         
  - Impact: The / separators are plain <span> elements — screen readers will announce "slash" between each breadcrumb item.
  - WCAG: 1.3.1 Info and Relationships — Level A                                                                                    
  - Recommendation: Add aria-hidden="true" to separator spans                                                                       
  - Suggested command: /harden
                                                                                                                                    
  [P2] Filter buttons have small touch targets
  - Location: web/src/pages/ProjectsPage.tsx:160-171                                                                                
  - Category: Responsive Design                                                                                                     
  - Impact: Filter buttons use px-3 py-1.5 text-[10px] — resulting in approximately 28-30px height, below the 44px WCAG 2.5.5
  recommendation.                                                                                                                   
  - WCAG: 2.5.8 Target Size (Minimum) — Level AA                                                                                    
  - Recommendation: Add min-h-[44px] to filter and tab buttons
  - Suggested command: /adapt                                                                                                       
                  
  [P2] Tab buttons in LoopDetailPage also undersized                                                                                
  - Location: web/src/pages/LoopDetailPage.tsx:228-240
  - Category: Responsive Design                                                                                                     
  - Impact: Same issue — py-1.5 yields ~30px height on mobile
  - Recommendation: Add min-h-[44px] on mobile breakpoints                                                                          
  - Suggested command: /adapt                                                                                                       
                                                                                                                                    
  [P2] Toast auto-dismiss not cancelable                                                                                            
  - Location: web/src/stores/toastStore.ts:23-25                                                                                    
  - Category: Accessibility                     
  - Impact: Toasts auto-dismiss after 4 seconds via setTimeout. Users with cognitive disabilities or screen reader users may not    
  have time to read them. WCAG 2.2.1 requires users can extend, adjust, or turn off time limits.                                
  - WCAG: 2.2.1 Timing Adjustable — Level A                                                                                         
  - Recommendation: Pause auto-dismiss on hover/focus; extend to 6s+ for error toasts
  - Suggested command: /harden                                                                                                      
                                                                                                                                    
  [P2] RichContent.tsx imports 20+ syntax highlighter languages eagerly
  - Location: web/src/components/loop/RichContent.tsx (identified by agent)                                                         
  - Category: Performance                                                                                                           
  - Impact: ~100-150KB of language grammars loaded even if the user never views code blocks. ConversationView lazy-loads RichContent
   itself, but the internal imports are eager.                                                                                      
  - Recommendation: Dynamic import() for language modules, or switch to a lighter highlighter                                       
  - Suggested command: /optimize                                                             
                                                                                                                                    
  [P2] Derived state recalculated inline in ProjectsPage
  - Location: web/src/pages/ProjectsPage.tsx:67-93                                                                                  
  - Category: Performance                                                                                                           
  - Impact: The projects memo runs O(n) grouping + sorting on every re-render triggered by any loop store update. For 100+ loops    
  this is noticeable. Could be extracted to a Zustand selector.                                                                     
  - Recommendation: Create a selectProjectSummaries() selector in loopStore                                                         
  - Suggested command: /optimize
                                                                                                                                    
  ---             
  P3 — Polish                                                                                                                       
                  
  [P3] Breadcrumb uses max-w-[150px] / max-w-[100px] fixed widths
  - Location: web/src/components/layout/Header.tsx:65,70                                                                            
  - Category: Responsive Design                                                                                                     
  - Impact: On very narrow screens (<320px), breadcrumb text will be heavily truncated. Minor since truncate handles overflow       
  gracefully.                                                                                                                       
  - Recommendation: Use responsive values: max-w-[100px] sm:max-w-[150px]                                                           
  - Suggested command: /adapt                                            
                                                                                                                                    
  [P3] role="document" on ConfirmDialog inner div
  - Location: web/src/components/shared/ConfirmDialog.tsx:93                                                                        
  - Category: Accessibility                                 
  - Impact: role="document" inside a <dialog> is semantically incorrect — the dialog already provides its own role. Minor since it  
  doesn't break anything.                                                                                                         
  - Recommendation: Remove role="document"                                                                                          
  - Suggested command: /polish            
                                                                                                                                    
  [P3] Debug document.title assignment in Escape handler
  - Location: web/src/App.tsx:109                                                                                                   
  - Category: Anti-Pattern                                                                                                          
  - Impact: document.title = \ESC: helpOpen=...`` is clearly debug code left in. Sets the page title to debug info on every Escape  
  press.                                                                                                                            
  - Recommendation: Remove the line                                                                                                 
  - Suggested command: /polish     
                                                                                                                                    
  [P3] Duplicate light-theme tokens in @media (prefers-color-scheme: light) block
  - Location: web/src/index.css:231-297                                                                                             
  - Category: Theming (maintenance)                                                                                                 
  - Impact: The file itself warns "This block duplicates .light tokens — keep both in sync." This is a maintenance burden and       
  divergence risk.                                                                                                                  
  - Recommendation: Use CSS layers or a shared mixin to avoid duplication                                                           
  - Suggested command: /normalize
                                                                                                                                    
  ---             
  Patterns & Systemic Issues                                                                                                        
                                                                                                                                    
  1. Unvalidated event payloads: Every event handler casts evt.payload as SomeType without validation. This is systemic across
  LoopDetailPage, GuidanceInput, EventRow, TaskCard, and ConversationView. A single breaking backend change would cascade through   
  the entire UI.  
  2. Touch targets consistently undersized: Filter buttons, tab buttons, and action buttons all use py-1 to py-1.5 padding, yielding
   ~28-32px heights. This is a pattern across ProjectsPage, LoopDetailPage, and Header.                                             
  3. animate-pulse used without motion-safe:: Found in StatusBadge.tsx:5,21,27, ProjectsPage.tsx:234,262, and App.tsx:56. The global
   reduced-motion override covers it, but the convention should be explicit.                                                        
                  