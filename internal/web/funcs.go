package web

import (
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"math"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	apis "gotracker/internal/apis"
	"gotracker/internal/core"
	"gotracker/internal/intro"
	"gotracker/internal/meta"
)

// icon paths (24x24, stroke-based, lucide-style)
var icons = map[string]string{
	"st-planned":   `<path d="M6 3h12v18l-6-4-6 4z"/>`,
	"st-current":   `<circle cx="12" cy="12" r="9"/><path d="m10 8 6 4-6 4z"/>`,
	"st-completed": `<circle cx="12" cy="12" r="9"/><path d="m8 12 3 3 5-6"/>`,
	"st-paused":    `<circle cx="12" cy="12" r="9"/><path d="M10 9v6M14 9v6"/>`,
	"st-dropped":   `<circle cx="12" cy="12" r="9"/><path d="m9 9 6 6M15 9l-6 6"/>`,
	"st-repeating": `<path d="M17 2l4 4-4 4"/><path d="M3 11V9a3 3 0 0 1 3-3h15"/><path d="M7 22l-4-4 4-4"/><path d="M21 13v2a3 3 0 0 1-3 3H3"/>`,
	"st-all":       `<rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/>`,
	"st-custom":    `<path d="M12 2l2.4 4.9 5.4.8-3.9 3.8.9 5.4L12 14.3l-4.8 2.6.9-5.4L4.2 7.7l5.4-.8z"/>`,
	"sidebar":      `<rect x="3" y="3" width="18" height="18" rx="2"/><path d="M9 3v18"/>`,
	"subtitles":    `<rect x="2" y="5" width="20" height="14" rx="2"/><path d="M6 13h4M14 13h4M6 16h8"/>`,
	"shuffle":      `<path d="M16 3h5v5M4 20 21 3M21 16v5h-5M15 15l6 6M4 4l5 5"/>`,
	"message":      `<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>`,
	"users":        `<path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M23 21v-2a4 4 0 0 0-3-3.9M16 3.1a4 4 0 0 1 0 7.8"/>`,
	"pause":        `<path d="M8 5v14M16 5v14"/>`,
	"tray":         `<path d="M22 12h-6l-2 3h-4l-2-3H2"/><path d="M5.5 5.1 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.5-6.9A2 2 0 0 0 16.8 4H7.2a2 2 0 0 0-1.7 1.1z"/>`,
	"home":         `<path d="M3 10.5 12 3l9 7.5V20a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z"/>`,
	"feather":      `<path d="M20 4C12 4 6 10 6 18v2h2c8 0 12-6 12-14V4z"/><path d="M6 20 15 11M10 12h5"/>`,
	"mask":         `<path d="M4 5c5 2 11 2 16 0v6c0 5-3.6 8-8 8s-8-3-8-8V5z"/><path d="M8.5 10.5h2M13.5 10.5h2M9 14.5c1.8 1.3 4.2 1.3 6 0"/>`,
	"school":       `<path d="M2 9 12 4l10 5-10 5L2 9z"/><path d="M6 11v5c3 2.5 9 2.5 12 0v-5M22 9v6"/>`,
	"alert":        `<path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"/><path d="M12 9v4M12 17h.01"/>`,
	"video-off":    `<path d="M16 16v1a2 2 0 0 1-2 2H3a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2h2m5.7 0H14a2 2 0 0 1 2 2v3.3l1 1L23 7v10"/><path d="M1 1l22 22"/>`,
	"marker":       `<path d="M19 21l-7-5-7 5V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z"/>`,
	"disc":         `<circle cx="12" cy="12" r="9.5"/><circle cx="12" cy="12" r="2.5"/><path d="M6.5 12A5.5 5.5 0 0 1 12 6.5"/>`,
	"film":         `<rect x="3" y="3" width="18" height="18" rx="2"/><path d="M7 3v18M17 3v18M3 8h4M3 16h4M17 8h4M17 16h4M3 12h18"/>`,
	"chat":         `<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>`,
	"cast":         `<path d="M2 8V6a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-6"/><path d="M2 12a9 9 0 0 1 8 8"/><path d="M2 16a5 5 0 0 1 4 4"/><path d="M2 20h.01"/>`,
	"tv":           `<rect x="2" y="6" width="20" height="14" rx="2"/><path d="m7 2 5 4 5-4"/>`,
	"anime":        `<path d="M11 3l1.9 5.1L18 10l-5.1 1.9L11 17l-1.9-5.1L4 10l5.1-1.9z"/><path d="M18.5 14.5l.8 2.2 2.2.8-2.2.8-.8 2.2-.8-2.2-2.2-.8 2.2-.8z"/>`,
	"book":         `<path d="M4 19.5V5a2 2 0 0 1 2-2h14v16H6.5A2.5 2.5 0 0 0 4 21.5 2.5 2.5 0 0 0 6.5 24H20"/><path d="M8 7h8M8 11h6"/>`,
	"comic":        `<path d="M4 4h16v12H9l-5 4z"/><path d="M8 8h8M8 12h5"/>`,
	"manga":        `<rect x="4" y="3" width="16" height="18" rx="1"/><path d="M12 3v18M4 9h8M12 14h8"/>`,
	"game":         `<path d="M6 11h4M8 9v4M15 12h.01M18 10h.01"/><rect x="2" y="6" width="20" height="12" rx="6"/>`,
	"vn":           `<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M5 19h14M8 9h8M8 12h5"/>`,
	"mod":          `<path d="M14.7 6.3a4 4 0 0 0-5.4 5.4L3 18l3 3 6.3-6.3a4 4 0 0 0 5.4-5.4l-2.6 2.6-2.4-.6-.6-2.4z"/>`,
	"dice":         `<rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="8" cy="8" r="1.3"/><circle cx="16" cy="16" r="1.3"/><circle cx="12" cy="12" r="1.3"/><circle cx="16" cy="8" r="1.3"/><circle cx="8" cy="16" r="1.3"/>`,
	"music":        `<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>`,
	"mic":          `<rect x="9" y="2" width="6" height="12" rx="3"/><path d="M5 10a7 7 0 0 0 14 0M12 17v5M8 22h8"/>`,
	"box":          `<path d="M21 8 12 3 3 8v8l9 5 9-5z"/><path d="m3 8 9 5 9-5M12 13v8"/>`,
	"search":       `<circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/>`,
	"plus":         `<path d="M12 5v14M5 12h14"/>`,
	"minus":        `<path d="M5 12h14"/>`,
	"chart":        `<path d="M3 3v18h18"/><path d="M7 15l4-4 3 3 5-6"/>`,
	"settings":     `<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>`,
	"import":       `<path d="M12 3v12M7 10l5 5 5-5"/><path d="M5 21h14"/>`,
	"export":       `<path d="M12 21V9M7 14l5-5 5 5"/><path d="M5 3h14"/>`,
	"owned":        `<path d="M20 7 12 3 4 7v10l8 4 8-4z"/><path d="m4 7 8 4 8-4M12 11v10"/><path d="m8 5 8 4"/>`,
	"heart":        `<path d="M20.8 4.6a5.5 5.5 0 0 0-7.8 0L12 5.7l-1-1.1a5.5 5.5 0 0 0-7.8 7.8l1 1.1L12 21l7.8-7.5 1-1.1a5.5 5.5 0 0 0 0-7.8z"/>`,
	"star":         `<path d="m12 2 3.1 6.3 6.9 1-5 4.9 1.2 6.8L12 17.8 5.8 21l1.2-6.8-5-4.9 6.9-1z"/>`,
	"list":         `<path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01"/>`,
	"grid":         `<rect x="3" y="3" width="7" height="7"/><rect x="14" y="3" width="7" height="7"/><rect x="3" y="14" width="7" height="7"/><rect x="14" y="14" width="7" height="7"/>`,
	"volume":       `<path d="M11 5 6 9H2v6h4l5 4z"/><path d="M15.5 8.5a5 5 0 0 1 0 7"/><path d="M19 5a10 10 0 0 1 0 14"/>`,
	"volume-x":     `<path d="M11 5 6 9H2v6h4l5 4z"/><path d="m22 9-6 6M16 9l6 6"/>`,
	"eye-hide":     `<path d="M3 3l18 18"/><path d="M10.6 5.1A10 10 0 0 1 12 5c6 0 10 7 10 7a17 17 0 0 1-3.2 3.9M6.1 6.1A17 17 0 0 0 2 12s4 7 10 7a9.7 9.7 0 0 0 5-1.4"/>`,
	// players: previous / next episode
	"skip-next": `<path d="M5 4.5 15 12 5 19.5z" fill="currentColor"/><path d="M19 5v14"/>`,
	"skip-prev": `<path d="M19 4.5 9 12l10 7.5z" fill="currentColor"/><path d="M5 5v14"/>`,
	// library views
	"v-large":     `<rect x="3" y="3" width="8" height="18" rx="1.5"/><rect x="13" y="3" width="8" height="18" rx="1.5"/>`,
	"v-wall":      `<rect x="3" y="3" width="4.5" height="4.5"/><rect x="9.75" y="3" width="4.5" height="4.5"/><rect x="16.5" y="3" width="4.5" height="4.5"/><rect x="3" y="9.75" width="4.5" height="4.5"/><rect x="9.75" y="9.75" width="4.5" height="4.5"/><rect x="16.5" y="9.75" width="4.5" height="4.5"/><rect x="3" y="16.5" width="4.5" height="4.5"/><rect x="9.75" y="16.5" width="4.5" height="4.5"/><rect x="16.5" y="16.5" width="4.5" height="4.5"/>`,
	"v-detail":    `<rect x="3" y="4" width="6" height="7" rx="1"/><path d="M12 5h9M12 9h6"/><rect x="3" y="13" width="6" height="7" rx="1"/><path d="M12 14h9M12 18h6"/>`,
	"v-table":     `<rect x="3" y="4" width="18" height="16" rx="1.5"/><path d="M3 9h18M3 14.5h18M9 4v16"/>`,
	"calendar":    `<rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/>`,
	"copy-search": `<path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/><circle cx="14.5" cy="14.5" r="5"/><path d="m22 22-3.9-3.9"/>`,
	"copy":        `<rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`,
	"scan":        `<path d="M3 7V5a2 2 0 0 1 2-2h2M17 3h2a2 2 0 0 1 2 2v2M21 17v2a2 2 0 0 1-2 2h-2M7 21H5a2 2 0 0 1-2-2v-2M7 12h10"/>`,
	"shield":      `<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>`,
	"refresh":     `<path d="M21 12a9 9 0 0 1-15 6.7L3 16M3 12a9 9 0 0 1 15-6.7L21 8"/><path d="M21 3v5h-5M3 21v-5h5"/>`,
	"edit":        `<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"/>`,
	"trash":       `<path d="M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6"/>`,
	"link":        `<path d="M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.7 1.7"/><path d="M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.7-1.7"/>`,
	"external":    `<path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6M15 3h6v6M10 14 21 3"/>`,
	"logout":      `<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9"/>`,
	"check":       `<path d="M20 6 9 17l-5-5"/>`,
	"x":           `<path d="M18 6 6 18M6 6l12 12"/>`,
	"menu":        `<path d="M3 6h18M3 12h18M3 18h18"/>`,
	"db":          `<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M3 5v14c0 1.7 4 3 9 3s9-1.3 9-3V5M3 12c0 1.7 4 3 9 3s9-1.3 9-3"/>`,
	"user":        `<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>`,
	"key":         `<circle cx="7.5" cy="15.5" r="5.5"/><path d="m21 2-9.6 9.6M15.5 7.5l3 3L22 7l-3-3"/>`,
	"clock":       `<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 3"/>`,
	"api":         `<path d="m16 18 6-6-6-6M8 6l-6 6 6 6"/>`,
	"eye-off":     `<path d="M17.9 17.9A10 10 0 0 1 12 20c-7 0-10-8-10-8a18 18 0 0 1 5-5.9M9.9 4.2A9 9 0 0 1 12 4c7 0 10 8 10 8a18 18 0 0 1-2.2 3.2M1 1l22 22"/>`,
	"sync":        `<path d="M21 12a9 9 0 1 1-3-6.7L21 8"/><path d="M21 3v5h-5"/>`,
	"play":        `<path d="m6 3 14 9-14 9z"/>`,
	"share":       `<circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/><path d="m8.6 13.5 6.8 4M15.4 6.5l-6.8 4"/>`,
	"more":        `<circle cx="5" cy="12" r="1.6" fill="currentColor"/><circle cx="12" cy="12" r="1.6" fill="currentColor"/><circle cx="19" cy="12" r="1.6" fill="currentColor"/>`,
	"floppy":      `<path d="M5 3h11l5 5v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z"/><path d="M7 3v5h8V3M7 21v-7h10v7"/>`,
	"tag":         `<path d="M20.6 13.4 13.4 20.6a2 2 0 0 1-2.8 0L3 13V3h10l7.6 7.6a2 2 0 0 1 0 2.8z"/><circle cx="7.5" cy="7.5" r="1.5"/>`,
	"sort":        `<path d="M7 4v16M3 16l4 4 4-4M17 20V4M13 8l4-4 4 4"/>`,
	"filter":      `<path d="M3 4h18l-7 8v6l-4 2v-8z"/>`,
	"radar":       `<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="5"/><path d="M12 12l6-6"/><circle cx="12" cy="12" r="1"/>`,
	"leaf":        `<path d="M5 19c0-9 6-14 15-14 0 9-5 15-14 15z"/><path d="M5 19l8-8"/>`,
	"barcode":     `<path d="M4 5v14M7 5v14M11 5v14M14 5v14M17 5v14M20 5v14M3 3h4M17 3h4M3 21h4M17 21h4"/>`,
	"photo":       `<rect x="3" y="5" width="18" height="15" rx="2"/><circle cx="9" cy="11" r="2"/><path d="m21 17-5-5-9 8"/>`,
	"upload":      `<path d="M12 16V4M7 9l5-5 5 5"/><path d="M5 20h14"/>`,
	"money":       `<rect x="2" y="6" width="20" height="12" rx="2"/><circle cx="12" cy="12" r="3"/><path d="M6 12h.01M18 12h.01"/>`,
	"pin":         `<path d="M12 22s7-6.2 7-12a7 7 0 1 0-14 0c0 5.8 7 12 7 12z"/><circle cx="12" cy="10" r="2.5"/>`,
	"layers":      `<path d="m12 2 10 5-10 5L2 7z"/><path d="m2 12 10 5 10-5M2 17l10 5 10-5"/>`,
	"zoom":        `<circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3M11 8v6M8 11h6"/>`,
	"sliders":     `<path d="M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12M20 18h0"/><circle cx="16" cy="6" r="2"/><circle cx="10" cy="12" r="2"/><circle cx="18" cy="18" r="2"/>`,
	"palette":     `<path d="M12 3a9 9 0 1 0 0 18c1.1 0 1.5-.8 1.5-1.6 0-1.1-.9-1.4-.9-2.5 0-.9.7-1.4 1.6-1.4H17a4 4 0 0 0 4-4c0-4.7-4-8.5-9-8.5z"/><circle cx="7.5" cy="11" r="1"/><circle cx="10" cy="7" r="1"/><circle cx="15" cy="7.5" r="1"/>`,
	"bell":        `<path d="M6 16V11a6 6 0 0 1 12 0v5l2 2H4z"/><path d="M10 20a2 2 0 0 0 4 0"/>`,
	"globe":       `<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/>`,
	"globe-off":   `<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/><path d="m3.5 3.5 17 17"/>`,
	"monitor":     `<rect x="2" y="4" width="20" height="13" rx="2"/><path d="M8 21h8M12 17v4"/>`,
	"flag":        `<path d="M5 21V4M5 4h11l-2 4 2 4H5"/>`,
	"select":      `<rect x="3" y="3" width="18" height="18" rx="3"/><path d="m8 12 3 3 5-6"/>`,
	"move":        `<path d="M7 7h13M16 3l4 4-4 4M17 17H4M8 13l-4 4 4 4"/>`,
	"building":    `<rect x="4" y="2" width="16" height="20" rx="2"/><path d="M9 22v-4h6v4M8 6h.01M12 6h.01M16 6h.01M8 10h.01M12 10h.01M16 10h.01M8 14h.01M12 14h.01M16 14h.01"/>`,
	"eye":         `<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>`,
	"download":    `<path d="M12 4v12M7 11l5 5 5-5"/><path d="M5 20h14"/>`,
	"flame":       `<path d="M12 22c4 0 7-3 7-7 0-4-3-6-4-10-2 2-3 4-3 6-1-1-2-2-2-4-2 2-5 5-5 8 0 4 3 7 7 7z"/>`,
	"folder":      `<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`,
	"wand":        `<path d="m15 4 5 5M4 20 15 9M14 3l1 1M20 9l1 1M18 2v2M22 6h-2"/>`,
	"info":        `<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7h.01"/>`,
	"wrench":      `<path d="M14.7 6.3a4 4 0 0 0-5.4 5.4L3 18l3 3 6.3-6.3a4 4 0 0 0 5.4-5.4l-2.6 2.6-2.4-.6-.6-2.4z"/>`,
	"cloud":       `<path d="M17.5 19a4.5 4.5 0 1 0-1.4-8.8A6 6 0 0 0 4.5 12 3.5 3.5 0 0 0 6 19z"/>`,
	"lock":        `<rect x="4" y="11" width="16" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>`,
	"chevron":     `<path d="m6 9 6 6 6-6"/>`,
	"rocket":      `<path d="M5 15c-1.5 1.5-2 5-2 5s3.5-.5 5-2M14 4c3 0 6 3 6 6-2 4-6 7-9 8l-5-5c1-3 4-7 8-9z"/><circle cx="14.5" cy="9.5" r="1.5"/>`,
	"stats-bar":   `<path d="M4 20V10M10 20V4M16 20v-7M22 20H2"/>`,
}

func iconHTML(name string, class ...string) template.HTML {
	p, ok := icons[name]
	if !ok {
		p = icons["box"]
	}
	c := "icon"
	if len(class) > 0 {
		c += " " + strings.Join(class, " ")
	}
	// #nosec G203 -- static SVG paths from the icons map; class names come from templates
	return template.HTML(`<svg class="` + c + `" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">` + p + `</svg>`)
}

var funcs = template.FuncMap{
	"icon":      iconHTML,
	"genreIcon": genreIcon,
	"jsIcons":   func() template.JS { return iconSet(jsIcons...) },
	"img":       cacheImageURL,
	"tagCol": func(st core.UserSettings, name string) template.CSS {
		if c := st.TagColor(name); c != "" {
			return template.CSS("--tc:" + string(safeColor(c))) // #nosec G203 -- safeColor only lets a validated colour through
		}
		return ""
	},
	"percent":     func(f float64) string { return strconv.Itoa(int(f*100+0.5)) + "%" },
	"imgStrict":   cacheImageURLStrict,
	"localServer": apis.LocalServer,
	"brand":       brandOf,
	// sameDay: was the record made on its own day (so its time of day is real)?
	"sameDay": func(ts, day string) bool {
		t, err := time.Parse(time.RFC3339, ts)
		return err == nil && t.Local().Format("2006-01-02") == day
	},
	"typeInfo":    func(t core.MediaType) core.TypeInfo { return t.Info() },
	"mediaType":   func(t string) core.MediaType { return core.MediaType(t) },
	"statusLabel": func(s core.Status, t core.MediaType) string { return s.Label(t) },
	// countries: "JP" or "China, South Korea" shown as names
	"countryViews": countryViews,
	"lifeLabel":    lifeLabel,
	"seasonOf":     core.SeasonOf,
	// web searches open on the user's search engine
	"searchEngines": func() []searchEngine { return searchEngines },
	"engineOf":      engineOf,
	"webEngines":    webEngines,
	"webSearch":     webSearchURL,
	"detailCrew":    detailCrew,
	"topTags":       topTags,
	"countries":     countryNames,
	"statuses":      func() []core.Status { return core.Statuses },
	"types":         func() []core.TypeInfo { return core.AllTypes() },
	"score": func(rs core.RatingSystem, v *float64) string {
		if v == nil {
			return ""
		}
		return rs.Format(*v)
	},
	"scoreShort": func(rs core.RatingSystem, v *float64) string {
		if v == nil {
			return ""
		}
		return rs.FormatShort(*v)
	},
	"scoreF":   func(rs core.RatingSystem, v float64) string { return rs.FormatShort(v) },
	"toStatus": func(s string) core.Status { return core.Status(s) },
	"scoreInput": func(rs core.RatingSystem, v *float64) string {
		if v == nil {
			return ""
		}
		u := rs.ToUser(*v)
		if rs.Step >= 1 {
			return fmt.Sprintf("%.0f", u)
		}
		return strings.TrimSuffix(fmt.Sprintf("%.1f", u), ".0")
	},
	// scoreMeaning: what the user's own score guide says about a score
	// ("8 = Very good"), for tooltips
	"scoreMeaning": func(guide map[string]string, rs core.RatingSystem, v *float64) string {
		if v == nil || len(guide) == 0 {
			return ""
		}
		u := rs.ToUser(*v)
		for _, k := range []string{strings.TrimSuffix(fmt.Sprintf("%.1f", u), ".0"), fmt.Sprintf("%.0f", math.Floor(u))} {
			if g := strings.TrimSpace(guide[k]); g != "" {
				return k + " = " + g
			}
		}
		return ""
	},
	"avg": func(v float64) string {
		if v <= 0 {
			return ""
		}
		return fmt.Sprintf("%.0f%%", v)
	},
	"firstLetter": func(s string) string {
		for _, r := range strings.TrimSpace(s) {
			return strings.ToUpper(string(r))
		}
		return "?"
	},
	"avg10": func(v float64) string {
		if v <= 0 {
			return ""
		}
		return fmt.Sprintf("%.1f", v/10)
	},
	"minutes": core.FormatMinutes,
	"hours":   func(m int) string { return fmt.Sprintf("%.1f", float64(m)/60) },
	"days":    func(m int) string { return fmt.Sprintf("%.1f", float64(m)/1440) },
	"add":     func(a, b int) int { return a + b },
	"add64":   func(a, b int64) int64 { return a + b },
	"sub":     func(a, b int) int { return a - b },
	"mul":     func(a, b int) int { return a * b },
	"div": func(a, b int) int {
		if b == 0 {
			return 0
		}
		return a / b
	},
	// localIcon: a play button for files that play (videos, games, music),
	// a floppy disk for the rest (books, comics, documents…)
	"keyLabel":   keyLabel,
	"hasPrefix":  strings.HasPrefix,
	"thousands":  thousands,
	"trimSuffix": strings.TrimSuffix,
	// fileQuality: "HD 1080p · HDR10" from a file name ("" when it says nothing)
	"fileQuality": func(name string) string {
		q, d := videoQuality([]string{name})
		if q == "" {
			return ""
		}
		if d != "" && d != "SDR" {
			return q + " · " + d
		}
		return q
	},
	"seasonEp": func(m *core.Media, ep int) [2]int { s, e := m.SeasonOf(ep); return [2]int{s, e} },
	"nowLocal": func() string { return time.Now().Format("2006-01-02T15:04") },
	"ordinal": func(n int) string {
		suf := "th"
		if n%100 < 11 || n%100 > 13 {
			switch n % 10 {
			case 1:
				suf = "st"
			case 2:
				suf = "nd"
			case 3:
				suf = "rd"
			}
		}
		return strconv.Itoa(n) + suf
	},
	"soundNames": func() []SoundInfo { return SoundNames },
	// roleNames: the names of the people with this role ("Developer"), or
	// with "!Developer" those without it, comma separated
	"roleNames": func(people []core.Person, role string) string {
		not := strings.HasPrefix(role, "!")
		role = strings.TrimPrefix(role, "!")
		var out []string
		for _, p := range people {
			if strings.EqualFold(p.Role, role) != not {
				if !not || p.Role == "" {
					out = append(out, p.Name)
				} else {
					out = append(out, p.Name+" ("+p.Role+")")
				}
			}
		}
		return strings.Join(out, ", ")
	},
	"fontGroups": func() []fontGroup { return fontGroups },
	"fontStack":  fontStack,
	// playsHere: libraries whose local files are watched or listened to in GoTracker's player
	"playsHere": playsHere,
	"playWay":   playWay,
	"localIcon": func(t core.MediaType) string {
		switch t {
		case core.Movie, core.TV, core.Anime, core.Game, core.VN, core.Music, core.Podcast, core.Course:
			return "play"
		}
		return "folder"
	},
	"mod": func(a, b int) int {
		if b == 0 {
			return 0
		}
		return a % b
	},
	"divf": func(a, b float64) float64 {
		if b == 0 {
			return 0
		}
		return math.Round(a / b)
	},
	"pct": func(a, b int) int {
		if b <= 0 {
			return 0
		}
		p := a * 100 / b
		if p > 100 {
			return 100
		}
		return p
	},
	"maxKV": func(kv []core.KV) int {
		m := 0
		for _, x := range kv {
			if x.Value > m {
				m = x.Value
			}
		}
		return m
	},
	"maxArr": func(a [10]int) int {
		m := 0
		for _, x := range a {
			if x > m {
				m = x
			}
		}
		return m
	},
	"join":      strings.Join,
	"lower":     strings.ToLower,
	"normTitle": core.NormTitle,
	"upper":     strings.ToUpper,
	"title": func(s string) string {
		if s == "" {
			return s
		}
		return strings.ToUpper(s[:1]) + s[1:]
	},
	"truncate": func(s string, n int) string {
		r := []rune(s)
		if len(r) <= n {
			return s
		}
		return strings.TrimSpace(string(r[:n])) + "…"
	},
	"paragraphs": func(s string) template.HTML {
		var b strings.Builder
		for _, p := range strings.Split(strings.TrimSpace(s), "\n") {
			if p = strings.TrimSpace(p); p != "" {
				b.WriteString("<p>" + template.HTMLEscapeString(p) + "</p>")
			}
		}
		return template.HTML(b.String()) // #nosec G203 -- every paragraph is escaped with HTMLEscapeString above
	},
	"json": func(v any) template.JS {
		b, _ := json.Marshal(v)
		return template.JS(b) // #nosec G203 -- encoding/json escapes <, > and & for safe embedding
	},
	"dict": func(kv ...any) map[string]any {
		m := map[string]any{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[fmt.Sprint(kv[i])] = kv[i+1]
		}
		return m
	},
	"seq": func(n int) []int {
		out := make([]int, n)
		for i := range out {
			out[i] = i
		}
		return out
	},
	"initial": func(name string) string {
		for _, r := range name {
			return strings.ToUpper(string(r))
		}
		return "?"
	},
	"limitText": limitText,
	"ageSteps":  func() []int { return core.AgeSteps },
	"features":  func() []core.Feature { return core.Features },
	"has": func(list []string, s string) bool {
		for _, x := range list {
			if x == s {
				return true
			}
		}
		return false
	},
	// date shows a date; the page re-formats it in the user's date format.
	"date": func(s string) template.HTML {
		d := core.NormDate(s)
		if d == "" {
			return template.HTML(template.HTMLEscapeString(s)) // #nosec G203 -- escaped above
		}
		t, _ := time.Parse("2006-01-02", d)
		return template.HTML(`<time data-d="` + d + `">` + t.Format("Jan 2, 2006") + `</time>`) // #nosec G203 -- built from a parsed date only
	},
	// dateText is date for attribute values (plain text, default format).
	"dateText": fmtDate,
	"ago": func(s string) string {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			if t2, err2 := time.Parse("2006-01-02", s); err2 == nil {
				t = t2
			} else {
				return s
			}
		}
		d := time.Since(t)
		switch {
		case d < time.Minute:
			return "just now"
		case d < time.Hour:
			return fmt.Sprintf("%dm ago", int(d.Minutes()))
		case d < 24*time.Hour:
			return fmt.Sprintf("%dh ago", int(d.Hours()))
		case d < 30*24*time.Hour:
			return fmt.Sprintf("%dd ago", int(d.Hours()/24))
		}
		return t.Format("Jan 2, 2006")
	},
	"ffmpeg": func() bool { return intro.FFmpeg() != "" },
	"ffmpegError": func() string {
		if stopped, why := intro.Stopped(); stopped {
			return why
		}
		return ""
	},
	"until": func(s string) string {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return ""
		}
		d := time.Until(t)
		if d < 0 {
			return "aired"
		}
		days := int(d.Hours() / 24)
		h := int(d.Hours()) % 24
		if days > 0 {
			return fmt.Sprintf("in %dd %dh", days, h)
		}
		return fmt.Sprintf("in %dh %dm", h, int(d.Minutes())%60)
	},
	"localTime": func(s string) string {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return s
		}
		return t.Local().Format("Mon Jan 2, 15:04")
	},
	"bytes": func(n int64) string {
		f := float64(n)
		for _, u := range []string{"B", "KB", "MB", "GB"} {
			if f < 1024 {
				return fmt.Sprintf("%.1f %s", f, u)
			}
			f /= 1024
		}
		return fmt.Sprintf("%.1f TB", f)
	},
	"host": func(s string) string {
		u, err := url.Parse(s)
		if err != nil {
			return s
		}
		return strings.TrimPrefix(u.Host, "www.")
	},
	// launchURL allows the game launchers' own links (and anything safeURL allows)
	"launchURL": func(s string) template.URL {
		for _, p := range []string{"steam://", "playnite://", "com.epicgames.launcher://", "goggalaxy://", "uplay://", "amazon-games://", "itch://"} {
			if strings.HasPrefix(s, p) && !strings.ContainsAny(s, "\"<>' ") {
				return template.URL(s) // #nosec G203 -- one of the launcher schemes above, no quotes or spaces
			}
		}
		if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") {
			return template.URL(s) // #nosec G203 -- scheme checked
		}
		return ""
	},
	"trailerOf": trailerOf,
	"safeURL": func(s string) template.URL {
		// http(s) links and paths on this site only ("//host" would be another site)
		if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") && !strings.HasPrefix(s, "/\\") {
			return template.URL(s) // #nosec G203 -- scheme checked above
		}
		return ""
	},
	"urlq":     url.QueryEscape,
	"query":    func(r interface{ URLQuery() url.Values }, k string) string { return r.URLQuery().Get(k) },
	"round":    func(f float64) int { return int(math.Round(f)) },
	"fmtf":     func(f float64) string { return strings.TrimSuffix(fmt.Sprintf("%.1f", f), ".0") },
	"homeName": func(k string) string { return core.HomeSectionNames[k] },
	"heatTitle": func(h core.HeatDay) string {
		t, _ := time.Parse("2006-01-02", h.Day)
		s := t.Format("Mon, Jan 2 2006")
		if h.Count == 0 {
			return "No activity · " + s
		}
		x := fmt.Sprintf("%d updates", h.Count)
		if h.Count == 1 {
			x = "1 update"
		}
		if h.Minutes > 0 {
			x += " · " + core.FormatMinutes(h.Minutes)
		}
		return x + " · " + s
	},
	"monthLabels": func(weeks [][]core.HeatDay) []string {
		out := make([]string, len(weeks))
		last, lastCol := "", -10
		for i, w := range weeks {
			if len(w) == 0 {
				continue
			}
			// label a column by the month of its last day so a label sits over
			// the week the month actually starts in
			t, _ := time.Parse("2006-01-02", w[len(w)-1].Day)
			m := t.Format("Jan")
			if m != last {
				// a label is ~3 columns wide: skip it when it would collide with the
				// previous one or run off the right edge
				if i-lastCol >= 3 && i < len(weeks)-2 {
					out[i] = m
					lastCol = i
				}
				last = m
			}
		}
		return out
	},
	"monthShort": func(k string) string {
		t, err := time.Parse("2006-01", k)
		if err != nil {
			return k
		}
		return t.Format("Jan")
	},
	"providerURL": func(m *core.Media, provider string) string {
		for _, id := range m.IDs {
			if id.Provider == provider {
				return id.URL
			}
		}
		return ""
	},
	"idLabel": func(p string) string {
		if l, ok := idLabels[p]; ok {
			return l
		}
		return p
	},
	"isAdmin":   func(u *core.User) bool { return u != nil && u.IsAdmin },
	"histValue": histValue,
	"statusText": func(st core.UserSettings, s core.Status, t core.MediaType, custom string) string {
		return TText(st.Language, st.StatusLabelFor(s, t, custom))
	},
	"statusColor": func(st core.UserSettings, s core.Status, custom string) template.CSS {
		return safeColor(st.StatusColorFor(s, custom))
	},
	// statusIcon draws the icon for a status (custom statuses get a star).
	"statusIcon": func(s core.Status, custom ...string) template.HTML {
		if len(custom) > 0 && custom[0] != "" {
			return iconHTML("st-custom", "st-ic")
		}
		if s == "" {
			return iconHTML("st-all", "st-ic")
		}
		return iconHTML("st-"+string(s), "st-ic")
	},
	"personName": func(st core.UserSettings, p core.Person) string { return st.PersonName(p) },
	"titleOf":    func(st core.UserSettings, m *core.Media) string { return st.DisplayTitle(m) },
	"priority": func(p int) string {
		if p < 0 || p >= len(core.PriorityLabels) {
			return ""
		}
		return core.PriorityLabels[p]
	},
	// score colours go into style attributes, so they are returned as (safe) CSS
	"scoreColor": func(v *float64) template.CSS {
		if v == nil {
			return ""
		}
		// 0 = red, 50 = amber, 100 = green
		return template.CSS(fmt.Sprintf("hsl(%d, 70%%, 50%%)", int(*v*1.2))) // #nosec G203 -- built from a number
	},
	"scoreColorF": func(v float64) template.CSS {
		if v <= 0 {
			return ""
		}
		return template.CSS(fmt.Sprintf("hsl(%d, 70%%, 50%%)", int(v*1.2))) // #nosec G203 -- built from a number
	},
	"money": func(v *float64, cur string) string {
		if v == nil {
			return ""
		}
		return fmt.Sprintf("%.2f %s", *v, cur)
	},
	"moneyN":     func(v float64) string { return fmt.Sprintf("%.2f", v) },
	"copyKind":   core.CopyKind,
	"moneyF":     func(v float64, cur string) string { return fmt.Sprintf("%.2f %s", v, cur) },
	"issueLabel": func(k string) string { return core.IssueLabels[k] },
	"notice":     meta.Notice,
	"until1": func(n int) []int {
		out := make([]int, n)
		for i := range out {
			out[i] = i + 1
		}
		return out
	},
	"epScore": func(m map[int]core.EpisodeRating, rs core.RatingSystem, ep int) string {
		r, ok := m[ep]
		if !ok || r.Score == nil {
			return ""
		}
		return rs.FormatShort(*r.Score)
	},
	"epVal": func(m map[int]core.EpisodeRating, ep int) float64 {
		if r, ok := m[ep]; ok && r.Score != nil {
			return *r.Score
		}
		return -1
	},
	"stars": func(rs core.RatingSystem) []float64 {
		var out []float64
		for v := rs.Step; v <= rs.Max+1e-9; v += rs.Step {
			out = append(out, v)
		}
		return out
	},
	"customFor": func(st core.UserSettings, base core.Status) []core.CustomStatus {
		var out []core.CustomStatus
		for _, c := range st.CustomStatuses {
			if c.Base == base {
				out = append(out, c)
			}
		}
		return out
	},
	"defaultColor": func(s core.Status) string { return core.DefaultStatusColors[string(s)] },
	"list4":        func() []string { return core.PriorityLabels },
	"seasonsOf":    func(m *core.Media) string { return seasonsString(m.Seasons) },
	"base":         filepath.Base,
	"list":         func(v ...string) []string { return v },
	"append":       func(xs []string, v string) []string { return append(append([]string(nil), xs...), v) },
	"slashPath":    filepath.ToSlash,
	"took":         tookText,
	"list5":        func() []string { return []string{"", "New / sealed", "Like new", "Good", "Fair", "Worn"} },
	"deref": func(v *float64) float64 {
		if v == nil {
			return 0
		}
		return *v
	},
	"jsonAttr": func(v any) string {
		b, _ := json.Marshal(v)
		return string(b)
	},
	"fieldLabel": func(f string) string {
		if l, ok := fieldLabels[f]; ok {
			return l
		}
		return f
	},
	"themes":    func() any { return Themes },
	"suggest":   suggestions,
	"encrypted": core.IsEncrypted,
	"favKey":    core.FavKey,
	"t":         func(p *Page, key string) string { return T(pageLang(p), key) },
	"tx":        func(p *Page, text string) string { return TText(pageLang(p), text) },
	"languages": Languages,
	// scoreDetail formats a score stored in an activity's detail (0-100)
	"scoreDetail": func(rs core.RatingSystem, s string) string {
		if v, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && v > 0 {
			return rs.Format(v)
		}
		return s
	},
	// statusMenu lists the statuses (and custom ones) for the right-click menu
	"statusMenu": func(st core.UserSettings, t core.MediaType) []map[string]string {
		var out []map[string]string
		for _, s := range core.Statuses {
			out = append(out, map[string]string{"v": string(s), "l": TText(st.Language, st.StatusLabelFor(s, t, ""))})
			for _, c := range st.CustomStatuses {
				if c.Base == s {
					out = append(out, map[string]string{"v": string(c.Base) + ":" + c.Key, "l": "    " + c.Label})
				}
			}
		}
		return out
	},
	"subScore": func(rs core.RatingSystem, m map[string]float64, k string) string {
		if v, ok := m[k]; ok && v > 0 {
			return rs.FormatShort(v)
		}
		return ""
	},
	"ageClass":   core.AgeClass,
	"deviceName": core.DeviceName,
	"hasAges":    core.HasAgeRatings,
	// srcOf: where a field came from, or nothing when no source was recorded
	// (so "Image:" and "()" never show with nothing after them)
	"srcOf": func(m *core.Media, field string) *core.SourceRef {
		if m == nil {
			return nil
		}
		if r, ok := m.Sources[field]; ok && strings.TrimSpace(r.Provider) != "" {
			return &r
		}
		return nil
	},
	"ageOptions": func() any { return core.AgeOptions },
	"subLabel":   subLabel,
	"splitLines": func(s string) []string {
		var out []string
		for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n\n") {
			if l = strings.TrimSpace(l); l != "" {
				out = append(out, l)
			}
		}
		return out
	},
	"weekday": func(i int) string { return [...]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}[i%7] },
	"maxArr7": func(a [7]int) int {
		m := 0
		for _, x := range a {
			if x > m {
				m = x
			}
		}
		return m
	},
	"hosting": hosting,
	// units: "1 episode", "12 episodes" (the unit names are plural)
	"units": func(n int, unit string) string {
		u := strings.ToLower(unit)
		if n == 1 {
			u = strings.TrimSuffix(u, "s")
		}
		return strconv.Itoa(n) + " " + u
	},
	// langTag: a locale code as an HTML language tag ("en_gb" → "en-GB")
	"langTag": func(code string) string {
		if code == "" {
			return "en"
		}
		if i := strings.IndexAny(code, "_-"); i > 0 {
			return code[:i] + "-" + strings.ToUpper(code[i+1:])
		}
		return code
	},
	"epTitle": epTitle,
	// tagLevel: 1 (rare) to 4 (most used), for sizing tag pills
	"tagLevel": func(n, most int) int {
		if most <= 1 || n <= 0 {
			return 1
		}
		switch r := float64(n) / float64(most); {
		case r > .66:
			return 4
		case r > .33:
			return 3
		case r > .12:
			return 2
		}
		return 1
	},
	// emptyTypes: how many of these libraries have no entries (0 when nothing has any,
	// so a new library list stays whole)
	"emptyTypes": func(ts []core.TypeInfo, counts map[core.MediaType]int) int {
		n, total := 0, 0
		for _, t := range ts {
			if counts[t.Key] == 0 {
				n++
			}
			total += counts[t.Key]
		}
		if total == 0 {
			return 0
		}
		return n
	},
	"inDocker":  InContainer.Load,
	"addrFixed": func() bool { return AddrFromFlag },
	"fsize": func(n int64) string {
		f := float64(n)
		for _, u := range []string{"B", "KB", "MB", "GB"} {
			if f < 1024 {
				return fmt.Sprintf("%.0f %s", f, u)
			}
			f /= 1024
		}
		return fmt.Sprintf("%.1f TB", f)
	},
	// pageQuery is the current query string with another page number. It is
	// returned as template.URL: as a plain string html/template escaped its "="
	// ("?page%3d2"), so every page link opened page 1 again.
	"withQuery": func(r *http.Request, key, value string) template.URL {
		q := r.URL.Query()
		q.Del("page")
		if q.Set(key, value); value == "" {
			q.Del(key)
		}
		return template.URL(q.Encode()) // #nosec G203 -- as pageQuery below
	},
	"pageQuery": func(r *http.Request, page int) template.URL {
		q := r.URL.Query()
		q.Set("page", fmt.Sprint(page))
		return template.URL(q.Encode()) // #nosec G203 -- produced by url.Values.Encode, so every value is escaped
	},
}

var idLabels = map[string]string{
	"anilist": "AniList", "mal": "MyAnimeList", "kitsu": "Kitsu", "mangadex": "MangaDex", "tvmaze": "TVmaze", "imdb": "IMDb", "tmdb": "TMDB", "tvdb": "TheTVDB",
	"openlibrary": "Open Library", "googlebooks": "Google Books", "comicvine": "Comic Vine", "steam": "Steam", "vndb": "VNDB", "modrinth": "Modrinth",
	"bgg": "BoardGameGeek", "itunes": "Apple Music", "musicbrainz": "MusicBrainz", "podcast": "Apple Podcasts", "trakt": "Trakt", "simkl": "Simkl",
	"letterboxd": "Letterboxd", "goodreads": "Goodreads", "isbn": "ISBN", "psn": "PlayStation", "xbox": "Xbox", "igdb": "IGDB", "hardcover": "Hardcover",
	"mangaupdates": "MangaUpdates", "audible": "Audible", "giantbomb": "Giant Bomb", "jikan": "Jikan (MyAnimeList)", "rawg": "RAWG", "bangumi": "Bangumi", "animethemes": "AnimeThemes", "listennotes": "Listen Notes", "metron": "Metron", "spotify": "Spotify", "epic": "Epic Games", "gog": "GOG", "ubisoft": "Ubisoft Connect", "amazon": "Amazon Games", "itch": "itch.io", "playnite": "Playnite", "anidb": "AniDB",
}

var reColor = regexp.MustCompile(`^(#[0-9a-fA-F]{3,8}|(rgb|hsl)a?\([0-9., %]+\))$`)

// safeColor lets a user-chosen colour into a style attribute only when it really
// is a colour (anything else could inject CSS).
func safeColor(c string) template.CSS {
	c = strings.TrimSpace(c)
	if reColor.MatchString(c) {
		return template.CSS(c) // #nosec G203 -- validated against reColor above
	}
	return ""
}

// metaDesc shortens a description for a page's meta description: plain text,
// about 160 characters, cut at a word.
func metaDesc(s string) string {
	s = strings.Join(strings.Fields(html.UnescapeString(reTag.ReplaceAllString(s, " "))), " ")
	if r := []rune(s); len(r) > 160 {
		s = string(r[:157])
		if i := strings.LastIndex(s, " "); i > 100 {
			s = s[:i]
		}
		s += "…"
	}
	return s
}

// countryNames spells out a title's countries ("JP,US" → "Japan, United States").
func countryNames(c string) string {
	var out []string
	for _, p := range strings.Split(c, ",") {
		if n := core.CountryName(p); n != "" {
			out = append(out, n)
		}
	}
	return strings.Join(out, ", ")
}

// thousands writes 12480 as "12,480".
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
