package pdf

import (
	"fmt"
	"math"
	"strings"
)

// week11Figure draws inside the activity's 220 × 100 coordinate system.
// Keep the paper white: the child supplies the fills, labels and missing lines.
func week11Figure(day int, section string) string {
	if day >= 56 && day <= 58 {
		return week12Figure(day, section)
	}
	if day < 51 || day > 55 {
		return ""
	}
	var f nileFigure
	f.WriteString(`<g fill="none" stroke="#24333b" stroke-width="0.85" stroke-linejoin="round" stroke-linecap="round" font-family="Arial, Liberation Sans, sans-serif">`)
	switch section {
	case "bib":
		f.bible(day)
	case "len":
		f.language(day)
	case "ide":
		f.geography(day)
	case "cie":
		f.science(day)
	case "mat":
		f.geometry(day)
	case "eng":
		f.english(day)
	case "ia":
		f.model(day)
	default:
		return ""
	}
	f.WriteString(`</g>`)
	return f.String()
}

type nileFigure struct{ strings.Builder }

func (f *nileFigure) line(d string) {
	fmt.Fprintf(f, `<path d="%s"/>`, d)
}

func (f *nileFigure) guide(d string) {
	fmt.Fprintf(f, `<path d="%s" stroke="#788990" stroke-width="0.6" stroke-dasharray="2 2"/>`, d)
}

func (f *nileFigure) box(x, y, w, h, r int) {
	fmt.Fprintf(f, `<rect x="%d" y="%d" width="%d" height="%d" rx="%d"/>`, x, y, w, h, r)
}

func (f *nileFigure) dot(x, y, r int) {
	fmt.Fprintf(f, `<circle cx="%d" cy="%d" r="%d" fill="white"/>`, x, y, r)
}

// All lettering is fixed artwork, never text from the child or the lesson.
func (f *nileFigure) label(x, y int, text string) {
	fmt.Fprintf(f, `<text x="%d" y="%d" font-size="5.6" text-anchor="middle" stroke="none" fill="#24333b">%s</text>`, x, y, text)
}

func (f *nileFigure) badge(x, y int, text string) {
	f.dot(x, y, 6)
	f.label(x, y+2, text)
}

// Repeated motifs are in local coordinates; inline them so multiple figures
// on the same sheet need neither SVG references nor document-wide IDs.
func (f *nileFigure) place(x, y int, scale float64, art string) {
	fmt.Fprintf(f, `<g transform="translate(%d %d) scale(%g)">%s</g>`, x, y, scale, art)
}

const (
	nileSun  = `<circle cx="13" cy="13" r="8"/><path d="M13 0v3m0 20v3M0 13h3m20 0h3M4 4l2 2m14 14 2 2M4 22l2-2M20 6l2-2"/>`
	nilePalm = `<path fill="white" d="M13 47Q18 30 16 13L19 12Q20 30 19 47Z M17 11Q5 -1 0 13Q8 9 17 11Q1 11 4 25Q10 16 17 11Q24 16 29 25Q32 12 17 11Q25 8 34 13Q28 -1 17 11Q19 4 13 1Q12 7 17 11Z"/>
		<path d="M16 21l3 2m-3 5 3 2m-4 5 4 2m-5 4 5 2"/>`
	nilePyramid = `<path fill="white" d="M1 35 30 1 61 35 40 40Z"/><path d="M30 1 40 40M23 10l10 1 5-1M11 24l25 3 14-3M17 25l-4 6m12-5-2 6m20-6 4 6"/>`
	nileBoat    = `<path fill="white" d="M1 34Q26 43 53 33L44 44H11Z M26 3Q15 21 7 30L26 34Z M29 6Q45 17 47 29L29 32Z"/>
		<path d="M27.5 1v37M7 30l5-4m6-10 8 2M29 11l9 5M10 40h33M1 48q5 3 10 0t10 0t10 0t10 0t11 0"/>`
	nileHome = `<path fill="white" d="M3 11H36V37H3Z M36 11 46 5V31L36 37Z M1 6H36L48 1V6L36 12H1Z"/>
		<path d="M1 6 12 1H48M36 6v6M10 37V21H21V37M25 17h7v7h-7Z M3 17h7m-4 0v-4m26 18h4m-7 6v-4m12-19v4"/>`
	nileGrain = `<path fill="white" d="M10 34Q1 32 1 22Q10 25 10 34Q20 31 20 20Q12 23 10 34Z M10 18Q4 8 10 1Q16 8 10 18Z M10 21Q2 18 3 9Q10 12 10 21Q17 18 17 9Q10 12 10 21Z"/><path d="M10 18V39"/>`
	nileJar   = `<path fill="white" d="M8 1H26V5H8Z M11 5V11C-3 18 1 33 11 41H23C33 33 37 18 23 11V5Z"/>
		<path d="M11 11H23M4 17Q17 20 30 17M5 33Q17 36 29 33M9 38H25"/>`
	nileScribe = `<path fill="white" d="M10 23Q3 31 7 45L2 53Q0 58 8 59H36L43 55Q44 51 37 51L26 47L21 27Z M11 22C-2 4 15 -3 23 7L24 13L27 16H24Q24 24 18 23V28Z"/>
		<path d="M2 23Q6 15 5 9Q8 -2 20 4L24 10H15Q14 22 18 25H2Z M20 14h1M8 29Q11 44 31 41L30 37L18 35L16 30M7 45l15-3 4 5-17 6 23 1M30 37l6-13M29 43l6 6 13-12-6-5-10 9M38 39l5-4"/>`
	nileBook  = `<path fill="white" d="M1 5Q13 1 23 7Q33 1 45 5V32Q34 28 23 34Q12 28 1 32Z"/><path d="M23 7V34M6 11l11 1m-11 5 11 1m-11 5 8 1M29 12l11-1m-11 7 11-1m-11 7 8-1"/>`
	nileBread = `<path fill="white" d="M1 17C1 -1 34 -6 40 14Q41 24 18 23Q1 23 1 17Z"/><path d="M9 6q6 0 7 6m1-9q6 1 7 6m2-6q5 2 6 6M4 17q16 6 34-2"/>`
	nileTent  = `<path fill="white" d="M1 20 13 2H33L45 20Z"/><path d="M13 2 25 20M8 20l5-11 5 11M11 0l2 2 2-2M31 0l2 2 2-2"/>`
)

func (f *nileFigure) bible(day int) {
	switch day {
	case 51: // The courtyard, the supper and five objects to search for.
		f.line("M4 65H30M181 65H216M10 65V29A23 23 0 0 1 56 29V45M68 45V29A42 24 0 0 1 152 29V45M164 45V29A23 23 0 0 1 210 29V65M69 34Q89 18 111 31T151 29")
		f.line("M121 45H54L38 71H178L164 45H144M38 71V76H178V71M44 76V95H53V76M162 76V95H171V76")
		f.place(62, 40, 1.05, nileBread)
		f.line("M120 36H145Q144 51 134 53V61L142 64H123L131 61V53Q121 51 120 36ZM122 42H143M128 52H137")
		// Oil lamp and wick, rolled parchment and a strapped sandal.
		f.line("M15 52Q26 48 43 52L50 46Q47 61 36 63H24Q17 61 15 52ZM17 53Q8 42 22 48L25 50M48 46Q41 40 48 33Q56 44 48 46Z")
		f.line("M177 22H201Q208 22 205 28H201V51H202Q208 51 205 57H177Q172 54 177 51V28Q172 25 177 22ZM177 28H201M177 51H201M183 34H197M183 40H194M183 46H198")
		f.line("M187 93Q180 85 192 80Q202 73 211 78Q217 83 208 89Q191 100 187 93ZM193 80L201 85L202 92M201 85L209 80")
	case 52: // Solid starts and light pencil guides.
		f.line("M3 70Q30 58 66 65T139 65T217 61M3 75Q30 63 66 70T139 70T217 66")
		f.line("M29 53V27H14V18H29V5H38V18M13 58Q32 48 55 58")
		f.guide("M38 18H53V27H38V53")
		f.line("M78 54Q73 33 89 17L110 10Q136 12 139 40V54H121V35Q120 22 108 22M95 54H78")
		f.guide("M108 22Q95 22 95 36V54H121")
		f.dot(134, 44, 13)
		f.line("M157 39H213V45H157ZM162 45V59H168V45M202 45V59H208V45M183 18Q159 17 162 35H182L179 30L184 26L180 22Z")
		f.guide("M190 18Q212 18 210 35H189L186 30L191 26L187 22Z")
		for i, text := range [][2]string{{"Está vacía", "It is empty"}, {"Lo reconocieron", "They recognized him"}, {"Murió", "He died"}} {
			x := 36 + i*74
			f.dot(x, 82, 1)
			f.label(x, 90, text[0])
			f.label(x, 97, text[1])
		}
	case 53:
		f.line("M44 27V84L30 91V95H66V91L52 84V27ZM30 91H66M44 74H52M44 79H52")
		for i := 0; i < 3; i++ {
			x, y := 6+12*i, 70-13*i
			fmt.Fprintf(f, `<path d="M%d 27Q%d %d 44 %dM%d 27Q%d %d 52 %d" stroke-width="3"/>`, x+6, x+6, y, y, 90-x, 90-x, y, y)
		}
		for x := 12; x <= 84; x += 12 {
			f.place(x-5, 3, 1, `<path d="M5 15Q-2 13 5 1Q13 12 5 15ZM0 17H10L8 24H2Z"/>`)
		}
		// Forks end at stones; only one route follows all the points of light.
		f.line("M106 96Q103 74 139 63Q158 56 126 47Q102 36 141 20L163 18M134 96Q125 81 155 72Q184 60 151 42Q128 33 165 25")
		f.line("M150 73Q187 74 200 92M162 67Q204 69 210 88M134 49Q111 51 98 66M119 43Q105 45 94 59M198 92l7-9 11 7v6h-18ZM91 63l6-7 8 8-5 5h-9Z")
		for _, p := range [][2]int{{118, 89}, {135, 73}, {157, 59}, {137, 44}, {126, 32}, {149, 23}} {
			fmt.Fprintf(f, `<path fill="#f9dd80" d="M%d %dl2 4 4 2-4 2-2 4-2-4-4-2 4-2Z"/>`, p[0], p[1]-6)
		}
		f.place(164, 6, 1, nileTent)
		f.line("M104 4Q103 17 116 16Q100 29 96 13Q95 7 104 4ZM193 47l3-7 3 7 7 2-7 3-3 7-3-7-7-3Z")
	case 54:
		for i, word := range []string{"pan / bread", "auto / car", "luz / light", "copa / cup", "tren / train", "tumba / tomb"} {
			x, y := 12+72*(i%3), 2+49*(i/3)
			f.place(x, y, 1, `<g transform="scale(1.5 1.1)">`+nileJar+`</g>`)
			f.label(x+26, y+30, word)
		}
	case 55:
		f.line("M75 30H145V70H75ZM79 34H141V66H79ZM110 26V20M110 74V80M71 50H62M149 50H158")
		f.place(92, 35, 0.8, nileTent)
		for _, p := range [][2]int{{58, 4}, {126, 4}, {58, 75}, {126, 75}, {7, 18}, {7, 61}, {168, 18}, {168, 61}} {
			f.place(p[0], p[1], 1, nileTent)
		}
		f.badge(110, 11, "N")
		f.badge(110, 89, "S")
		f.label(30, 52, "O / W")
		f.label(190, 52, "E")
		f.line("M42 50H62M158 50H178M84 63H136")
	}
}

// Three panels with one or two handwriting lines below the art.
func (f *nileFigure) cards() {
	for _, x := range []int{2, 76, 150} {
		f.box(x, 3, 68, 94, 4)
		f.place(x, 0, 1, `<path stroke="#84959d" stroke-width="0.6" d="M6 74H62M6 90H62"/>`)
	}
}

func (f *nileFigure) river() {
	f.line("M3 63Q40 57 98 64T217 62M3 90Q40 84 91 92T217 89")
	f.line("M13 73q5 3 10 0t10 0M45 81q5-3 10 0t10 0M155 78q5 3 10 0t10 0M185 71q6-3 12 0t12 0M194 84h13M80 72h13M8 82h12")
}

func (f *nileFigure) language(day int) {
	switch day {
	case 51:
		f.river()
		f.place(9, 7, 0.95, nileScribe)
		f.place(98, 25, 1.2, nileBoat)
		f.place(58, 27, 0.86, nileJar)
		f.place(142, 4, 1.15, nilePyramid)
		f.line("M140 45Q156 41 170 46T216 44M97 14q4-4 8 1 4-5 8-1M122 9q3-3 6 1 3-4 6-1")
		f.badge(48, 14, "1")
		f.badge(98, 39, "2")
		f.badge(71, 16, "3")
		f.badge(207, 14, "4")
	case 52:
		for _, x := range []int{2, 76, 150} {
			f.place(x, 4, 1, `<path d="M8 11H61V68H8Z M8 11Q-3 6 8 1H61Q70 6 61 11Q54 7 61 1M8 68Q-3 74 8 79H61Q70 74 61 68Q54 74 61 79M8 11Q16 6 8 1M8 68Q16 74 8 79M9 90H59"/>`)
		}
		f.place(16, 18, 0.72, nileBoat)
		f.line("M15 58H58M15 64H58M15 69H42M91 23H125M91 30H119M91 37H125M91 44H119M91 53H131M91 60H118M91 67H131")
		f.line("M174 33C172 15 201 16 197 33C196 40 187 40 187 48H181C181 35 191 37 191 29C191 24 181 24 180 33Z M166 63H202M170 68H198")
		f.dot(184, 55, 3)
	case 53:
		for i, hints := range [][2]string{{"Vida", "Life"}, {"Explicación", "Explanation"}, {"Hecho reciente", "Recent event"}} {
			x := 36 + 74*i
			f.box(x-33, 4, 66, 57, 2)
			f.dot(x, 65, 1)
			f.dot(x, 81, 1)
			f.label(x, 89, hints[0])
			f.label(x, 96, hints[1])
		}
		// Calendar, headline space and columns of newsprint.
		f.line("M9 24H63M9 28H63M40 33H63V54H40ZM40 39H63M45 31V36M58 31V36M9 36H34M9 42H34M9 48H34M9 54H25")
		f.label(51, 49, "1922")
		// Portrait with field hat and moustache.
		f.line("M94 21Q95 8 110 8T126 21ZM90 21H130Q134 25 127 25H93Q86 25 90 21ZM98 25Q99 42 110 42T122 25M103 29H105M115 29H117M110 29L108 33H111M102 37Q106 33 110 35Q114 33 118 37Q106 39 102 37ZM87 49Q91 41 102 41L110 49L118 41Q129 41 133 49Z")
		f.label(110, 57, "H. Carter")
		f.line("M155 36H166L172 48H197L202 36H213M155 30H213M171 39H198M178 33V16M174 20L178 16L182 20M191 33V16M187 20L191 16L195 20")
		f.place(155, 13, 0.58, nileGrain)
		f.place(201, 13, 0.58, nileGrain)
		f.label(184, 57, "Nilo / Nile")
	case 54:
		for i, names := range [][2]string{{"Poema", "Poem"}, {"Adivinanza", "Riddle"}, {"Noticia", "News"}, {"Cuento", "Story"}} {
			x := 5 + i*54
			f.box(x, 3, 48, 36, 2)
			f.place(x, 65, 1, `<path d="M1 31V7L6 1H42L47 7V31ZM1 7H47M12 10H36V13H12Z"/>`)
			f.label(x+24, 86, names[0])
			f.label(x+24, 93, names[1])
			f.dot(x+24, 43, 1)
			f.dot(x+24, 62, 1)
		}
		f.place(8, 6, 0.56, nileBoat)
		f.line("M31 9H47M35 14H47M39 19H47M66 10H100V16H66ZM66 22H78V33H66ZM82 22H100M82 27H100M82 32H95")
		f.line("M120 16C119 4 144 4 142 16Q141 22 133 24V27H128Q127 21 135 17Q141 11 130 12Q125 12 125 16Z")
		f.dot(131, 32, 2)
		f.line("M175 10H206M175 16H197M175 22H206M175 28H197M175 34H206")
	case 55:
		f.cards()
		f.place(15, 16, 0.93, nileBook)
		f.place(87, 16, 0.93, nileBook)
		f.badge(36, 12, "A")
		f.badge(110, 12, "B")
		f.line("M164 12Q184 7 204 12Q217 30 203 43H185L169 54L173 43Q150 33 164 12Z")
		f.label(184, 29, "¿ ... ?")
	}
}

// North is up. The Nile branches into the Mediterranean; the two gulfs
// separate Sinai from the Egyptian mainland and Arabia.
const nileMap = `<path d="M2 17L23 19 36 17 52 23 64 22 73 18 86 14 96 16 102 20 113 19 123 14 128 3
	M113 19L111 27 123 43 131 27 128 44 137 52 145 69 156 81 159 97
	M110 29L116 45 123 55 127 67 136 78 141 97M110 29L111 27
	M3 36L12 31 21 36 27 33 33 36M10 78L23 71 35 78 44 74 54 78M24 83H36M44 43H52M7 49H15"/>
	<path d="M69 97Q83 89 76 79T82 61Q85 57 76 51T78 36L84 29 73 18M91 16L89 29Q79 44 85 48T88 64Q78 73 83 81T77 97" stroke-width="0.6"/>
	<path d="M74 97C92 80 67 79 84 62C93 52 70 52 80 40L86 29 78 17M86 29L88 15M86 29L98 18" stroke="#397c9c" stroke-width="1.6"/>
	<path d="M4 9q4 3 8 0t8 0M110 5q2 2 4 0t4 0M135 72l5 3 3-2M146 91l5 3 3-2"/>`

const nileCompass = `<path d="M20 1 25 15 39 20 25 25 20 39 15 25 1 20 15 15Z M20 1V39M1 20H39M10 10L15 15M25 25L30 30M30 10L25 15M15 25L10 30"/><circle cx="20" cy="20" r="3" fill="white"/>`

func (f *nileFigure) geography(day int) {
	switch day {
	case 51:
		f.WriteString(nileMap)
		f.label(66, 10, "Mediterráneo / Mediterranean")
		f.label(35, 52, "Egipto / Egypt")
		f.line("M84 59L62 66H10M168 19V6L164 12M168 6L172 12")
		f.label(168, 26, "N")
		f.place(162, 38, 1, nileBoat)
	case 52:
		f.WriteString(`<g transform="translate(13 0) scale(0.88 0.72)">`)
		f.river()
		f.place(54, 9, 1.2, nileHome)
		f.place(160, 4, 1, nileScribe)
		f.place(94, 49, 0.84, nileBoat)
		// The channel joins the field to the river.
		f.line("M36 65Q20 55 37 39L44 36Q30 56 48 64M4 39H31M4 45H26M4 51H23M52 54H109M119 53H150")
		for _, x := range []int{3, 15, 27} {
			f.place(x, 14, 0.58, nileGrain)
		}
		f.line("M115 47V24Q126 1 139 24V47ZM115 24H139M123 15V10H131V15M123 30H131V37H123ZM115 43H139")
		f.WriteString(`</g>`)
		for i, text := range [][2]string{{"Granero", "Granary"}, {"Barca", "Boat"}, {"Escriba", "Scribe"}, {"Canal", "Canal"}, {"Casa de adobe", "Adobe house"}} {
			x := 21 + i*44
			f.dot(x, 81, 1)
			f.label(x, 89, text[0])
			f.label(x, 96, text[1])
		}
	case 53:
		f.WriteString(nileMap)
		f.place(167, 29, 1, nileCompass)
		f.line("M181 25H193M181 79H193M152 52H164M210 52H218M40 11H88M12 58H59M85 55L149 14H209M147 84L161 92H214")
		f.label(35, 94, "África / Africa")
	case 54:
		f.WriteString(nileMap)
		f.label(65, 10, "Mediterráneo / Mediterranean")
		f.line("M83 55L149 15H209")
		f.label(179, 12, "Desierto / Desert")
		f.place(167, 31, 1, nileCompass)
		f.label(187, 26, "S")
		f.label(187, 81, "N")
		f.label(157, 53, "O / W")
		f.label(213, 53, "E")
		f.line("M8 91H60M165 93H214")
	case 55:
		f.cards()
		f.place(4, 9, 0.4, nileMap)
		f.place(82, 12, 0.88, nileHome)
		f.place(123, 17, 0.9, nileGrain)
		f.line("M80 50Q98 47 111 51T140 50M86 56H99M108 55H116")
		f.line("M156 26L181 8 206 26ZM161 26V50H201V26M175 50V33H186V50M190 32H197V41H190ZM166 32H171V41H166ZM206 50H210M157 50H161")
	}
}

// Same glass and water level throughout, so only the contents change.
const (
	nileGlass = `<ellipse cx="22" cy="4" rx="21" ry="3"/><path d="M1 4L5 47Q22 53 39 47L43 4M5 44Q22 49 39 44M3 14Q22 18 41 14"/>`
	nileOil   = `<path d="M4 25Q22 29 40 25"/><path stroke="#bb8520" d="M9 20l5 1m4 1h4m7-1 7-1"/>`
	nileSand  = `<path d="M5 34Q12 31 20 35T40 33M9 40l2-2m3 4h2m1-4 2 1m3 4 2-1m4-2h2m2 3 2-2m1-4 1 1"/>`
	nileCloud = `<path d="M7 20l2 1m7-1 1 1m8 0 2 1m7-2h2M12 26l2 1m6-1h2m8 0 2-1m5 3h1M8 32h2m5-1 1 1m7-1 1 1m5 0h2m3 3 2-1M10 38l1 1m8-2h2m5 1h1m4 3h2m-19 1h2m6 1 1-1"/>`
)

func (f *nileFigure) science(day int) {
	switch day {
	case 51:
		for i, content := range []string{nileCloud, nileSand, nileOil} {
			x := 37 + i*73
			f.place(x-27, 16, 1.24, nileGlass+content)
			f.label(x, 10, []string{"0 min", "10 min", "Agua / Water + ?"}[i])
		}
		f.line("M10 93H65M83 93H138M156 93H211")
	case 52:
		f.label(55, 10, "Agua + sal / Water + salt")
		f.label(165, 10, "Agua + aceite / Water + oil")
		f.place(27, 16, 1.28, nileGlass)
		f.place(137, 16, 1.28, nileGlass+nileOil)
		f.line("M12 94H98M122 94H208")
	case 53:
		f.label(54, 9, "Arena gruesa / Coarse sand")
		f.label(166, 9, "Agua + sal / Water + salt")
		f.guide("M110 6V94")
		f.place(3, 20, 0.75, nileGlass+nileSand)
		// A folded paper cone rests in the funnel. Empty receiving glass.
		f.line("M52 32L74 53V61H79V53L101 32ZM56 32L54 23L64 26L76 21L88 26L99 23L97 32M64 26L76 50L88 26M60 29H93")
		f.line("M60 59H70M83 59H93L90 88Q76 93 62 88L60 59M63 84Q76 89 90 84M74 68Q77 61 79 68Q77 74 74 68Z")
		f.label(26, 77, "Filtro de papel")
		f.label(26, 85, "Paper filter")
		f.line("M38 70L54 43 61 35")
		f.place(118, 20, 0.75, nileGlass)
		f.place(170, 15, 1.35, nileSun)
		f.WriteString(`<ellipse cx="178" cy="76" rx="36" ry="11"/><ellipse cx="178" cy="76" rx="28" ry="7"/>`)
		f.line("M142 76Q150 92 165 92H191Q205 92 214 76M160 62q-3-3 0-6t0-6M177 63q-3-3 0-6t0-6M194 62q-3-3 0-6t0-6")
	case 54:
		for i, name := range []string{"Arena / Sand", "Aceite / Oil", "Sal / Salt", "Azúcar / Sugar"} {
			x := 29 + i*54
			f.label(x, 8, name)
			f.place(x-16, 11, 0.74, nileGlass+[]string{nileSand, nileOil, "", ""}[i])
			f.dot(x, 52, 1)
		}
		for i, names := range [][2]string{{"Homogénea", "Homogeneous"}, {"Heterogénea", "Heterogeneous"}} {
			x := 24 + 60*i
			f.place(x-21, 74, 1, `<path d="M1 1H51L47 22H5ZM2 4H50M5 19H47"/>`)
			f.label(x+5, 85, names[0])
			f.label(x+5, 92, names[1])
		}
		f.line("M126 75L140 91H146L161 75ZM129 75L128 70L138 72L144 69L151 72L159 70L158 75M138 75L143 88L150 75")
		f.label(143, 98, "Filtro / Filter")
		f.place(186, 68, 0.9, nileSun)
		f.label(198, 98, "Sol / Sun")
	case 55:
		f.place(25, 2, 0.8, nileGlass)
		f.place(160, 2, 0.8, nileGlass+nileSand)
		for i, text := range []string{"Color / Color", "Capas / Layers", "Método / Method"} {
			y := 47 + 17*i
			f.label(110, y+9, text)
			f.box(5, y, 77, 14, 2)
			f.box(138, y, 77, 14, 2)
		}
	}
}

// Use the same computed vertices for pencil targets and edges. Rounding to
// a square dot grid would make the regular heptagon visibly irregular.
func nileVertex(x, y, radius, sides, i int) (float64, float64) {
	angle := math.Pi * float64(2*i+1) / float64(sides)
	return float64(x) + float64(radius)*math.Sin(angle), float64(y) + float64(radius)*math.Cos(angle)
}

func (f *nileFigure) polygon(x, y, radius, sides int, unfinished bool) {
	var d strings.Builder
	for i := 0; i < sides; i++ {
		px, py := nileVertex(x, y, radius, sides, i)
		if i == 0 {
			d.WriteString("M")
		}
		if !unfinished || i < sides-1 {
			fmt.Fprintf(&d, "%.2f %.2f ", px, py)
		}
		if unfinished {
			fmt.Fprintf(f, `<circle cx="%.2f" cy="%.2f" r="1.3" fill="#24333b" stroke="none"/>`, px, py)
		}
	}
	if !unfinished {
		d.WriteString("Z")
	}
	f.line(d.String())
}

func (f *nileFigure) geometry(day int) {
	switch day {
	case 51:
		// Separate silhouettes: no shared edges or hidden composite polygons.
		f.line("M7 88L16 34H38L46 88ZM174 88L182 34H204L213 88ZM48 32H172V44H48ZM53 50H70V88H53ZM150 50H167V88H150ZM98 52H122V88H98Z")
		f.line("M12 29L27 7L42 29ZM178 29L193 7L208 29ZM49 26L67 8L85 26ZM135 26L153 8L171 26Z")
		for _, x := range []int{84, 136} {
			f.polygon(x, 60, 10, 5, false)
			f.polygon(x, 81, 10, 6, false)
		}
		f.dot(110, 16, 12)
		f.dot(27, 58, 8)
		f.dot(193, 58, 8)
	case 52:
		f.WriteString(`<g stroke="none" fill="#c3ccd0">`)
		for x := 6; x < 220; x += 8 {
			for y := 6; y <= 68; y += 8 {
				fmt.Fprintf(f, `<circle cx="%d" cy="%d" r="0.65"/>`, x, y)
			}
		}
		f.WriteString(`</g>`)
		for i := 0; i < 3; i++ {
			f.polygon(29+54*i, 36, 23, 6+i, true)
		}
		f.line("M174 54L182 14H206")
		for _, p := range [][2]int{{174, 54}, {182, 14}, {206, 14}, {214, 46}} {
			f.dot(p[0], p[1], 1)
		}
		f.line("M6 87H52M60 87H106M114 87H160M168 87H214")
	case 53:
		f.box(4, 4, 212, 92, 0)
		f.box(11, 15, 56, 56, 0)
		f.label(39, 45, "4")
		f.line("M71 15H148M71 71H148M71 19H148M71 67H148M77 59L109 23L142 59Z")
		f.label(109, 49, "5")
		f.polygon(182, 43, 29, 6, false)
		f.label(182, 45, "8")
		for _, x := range []int{17, 49, 81, 113, 145, 177, 202} {
			f.polygon(x, 84, 9, 8, false)
			f.label(x, 86, "8")
		}
	case 54:
		// One continuous orthogonal route: 5, 6, 7, 8, 5, 6.
		for i, n := range []int{5, 6, 3, 0, 4, 7, 8, -1, 0, 3, 5, 6} {
			x, y := 50+40*(i%4), 18+32*(i/4)
			f.box(x-20, y-16, 40, 32, 0)
			switch n {
			case 0:
				f.dot(x, y, 11)
			case -1:
				f.line("M160 44L170 38L181 46L177 60H163")
			default:
				f.polygon(x, y, 12, n, false)
				px, py := nileVertex(x, y, 12, n, 0)
				fmt.Fprintf(f, `<circle cx="%.2f" cy="%.2f" r="1.3" fill="#24333b" stroke="none"/>`, px, py)
			}
		}
		f.line("M3 27H24V24H3ZM5 24V12H9V24M18 24V12H22V24M3 12H24L13 4ZM25 18H30M190 82H196M196 68Q206 63 200 78T198 96M210 68Q220 63 214 78T212 96M205 87L207 82")
	case 55:
		f.line("M5 70L43 23L80 70ZM92 29H210V40H92ZM95 47H113V77H95ZM189 47H207V77H189ZM89 81H213V87H89Z")
		f.polygon(134, 61, 15, 5, false)
		f.polygon(169, 61, 15, 8, false)
		f.guide("M29 39L18 15M103 57L85 91M134 61L120 15M169 61L177 15")
		f.line("M4 15H51M35 91H85M78 15H120M177 15H216M25 36L29 39L29 34M99 60L103 57V62M130 58L134 61L135 56M167 56L169 61L173 57")
	}
}

const (
	nileDunes = `<path d="M1 33Q13 20 23 29T47 37M1 38Q19 42 33 29L47 22M4 44H13M34 45H42M19 49H25M29 40H31"/>` + nileSun
	nileBends = `<path d="M18 1C28 7 10 12 10 17C10 25 30 23 30 30C30 37 3 34 1 50H21C24 42 46 42 46 30C46 18 20 21 20 17C20 13 37 9 23 1Z M16 18l3 2M33 27l4 2M12 46l7-4M25 6l-2 3"/>`
)

func (f *nileFigure) english(day int) {
	switch day {
	case 51:
		for i, art := range []string{nileBends, nileDunes, nileGlass, nilePyramid} {
			x := 2 + i*54
			f.box(x, 5, 50, 89, 3)
			if i == 3 {
				f.place(x+2, 30, 0.75, art)
				f.place(x+36, 45, 0.43, nilePalm)
			} else {
				f.place(x+4, 16, 0.91, art)
			}
			f.place(x, 0, 1, `<path d="M5 83H45"/>`)
		}
		f.line("M117 35Q110 45 117 46Q124 45 117 35ZM151 44Q145 52 151 53Q157 52 151 44Z")
	case 52:
		f.river()
		f.place(9, 10, 1.36, nileHome)
		f.place(89, 24, 1.22, nileBoat)
		f.place(167, 30, 0.74, nilePalm)
		f.line("M4 61H76M6 56H18M158 65Q174 61 199 66M205 53q4-4 8 0")
	case 53:
		f.cards()
		f.place(8, 9, 1.13, nileDunes)
		f.place(83, 8, 1.07, nileBends)
		f.place(153, 12, 0.88, nileHome)
		f.place(196, 11, 0.88, nileGrain)
		f.line("M153 48H215M153 54Q168 50 186 54T215 54M153 62Q170 58 187 62T215 62M158 58H166M191 58H205")
	case 54:
		f.line("M2 41Q32 34 60 44T119 44T218 47M2 63Q29 58 65 65T132 64T218 68M13 53q4 4 8 0t8 0M115 54q4 4 8 0t8 0M181 55q4 4 8 0t8 0")
		f.place(44, 4, 1.15, nileBoat)
		f.place(153, 4, 0.85, nileHome)
		f.box(33, 76, 154, 18, 4)
		f.label(110, 87, "La casa está en el río. / The house is in the river.")
	case 55:
		f.river()
		f.place(8, 28, 0.8, nileHome)
		f.place(56, 28, 0.72, nilePalm)
		f.place(147, 20, 1, nilePyramid)
		f.place(87, 41, 0.82, nileBoat)
		for i, text := range []string{"casa / house", "Nilo / Nile", "pirámide / pyramid"} {
			x := 35 + i*74
			f.place(x-31, 2, 1, `<path d="M8 1H54Q61 1 61 8Q61 15 54 15H35L31 21L27 15H8Q1 15 1 8Q1 1 8 1Z"/>`)
			f.label(x, 12, text)
		}
	}
}

// Stud patterns and profile distinguish the parts even in a grayscale copy.
func (f *nileFigure) brick(x, y, columns int, color string) {
	if columns == 0 {
		f.place(x, y, 1, `<path d="M1 21V2H11L31 17V21ZM11 2V17H31M1 17H11M4 2V0H8V2"/>`)
	} else {
		f.box(x, y, columns*10, 21, 1)
		for i := 0; i < columns; i++ {
			f.dot(x+5+i*10, y+4, 3)
			f.dot(x+5+i*10, y+13, 3)
		}
		f.place(x, y, 1, fmt.Sprintf(`<path d="M0 17H%d"/>`, columns*10))
	}
	fmt.Fprintf(f, `<path stroke="%s" stroke-width="2.6" d="M%d %dh7"/>`, color, x+2, y+19)
}

func (f *nileFigure) model(day int) {
	switch day {
	case 51:
		// Three bricks stay apart: 2 red, 4 yellow, 8 blue.
		f.brick(18, 22, 2, "#b4332a")
		f.label(28, 58, "Rojo / Red")
		f.label(28, 68, "2")
		f.brick(62, 22, 4, "#dfae20")
		f.label(82, 58, "Amarillo / Yellow")
		f.label(82, 68, "4")
		f.brick(128, 22, 8, "#2674bc")
		f.label(168, 58, "Azul / Blue")
		f.label(168, 68, "8")
	case 52:
		// Side views: the stud sticks out, then the same three bricks seat.
		f.label(48, 10, "Mal / Bad")
		f.box(16, 68, 64, 16, 1)
		f.box(40, 58, 12, 12, 1)
		f.box(16, 40, 64, 14, 1)
		f.box(40, 30, 12, 12, 1)
		f.box(16, 16, 64, 12, 1)
		f.label(48, 96, "Tachón afuera")
		f.label(158, 10, "Bien / Good")
		f.box(126, 70, 64, 18, 1)
		f.box(150, 64, 12, 8, 1)
		f.box(126, 52, 64, 18, 1)
		f.box(150, 46, 12, 8, 1)
		f.box(126, 34, 64, 18, 1)
		f.label(158, 96, "Tachón adentro")
	case 53:
		// Six courses on a base. Blue rows use fewer, wider pieces.
		type course struct {
			n     int
			color string
			name  string
		}
		courses := []course{
			{16, "#b4332a", "6 Roja"},
			{8, "#dfae20", "5 Amarilla"},
			{4, "#2674bc", "4 Azul"},
			{16, "#b4332a", "3 Roja"},
			{8, "#dfae20", "2 Amarilla"},
			{4, "#2674bc", "1 Azul"},
		}
		const wallX, wallW = 8, 128
		for i, course := range courses {
			y := 2 + i*12
			seg := wallW / course.n
			for s := 0; s < course.n; s++ {
				f.box(wallX+s*seg, y, seg-1, 10, 1)
			}
			fmt.Fprintf(f, `<path stroke="%s" stroke-width="2.2" d="M%d %dh%d"/>`, course.color, wallX, y+9, wallW-2)
			f.label(176, y+8, course.name)
		}
		f.box(4, 76, 140, 12, 1)
		f.label(74, 84, "Base")
	case 54:
		// Plan of the 4 m by 3 m room. The gaps are the door and the two windows.
		f.line("M24 12H70M98 12H148M24 12V92M24 92H52M80 92H148M148 12V38M148 58V92")
		f.line("M70 12V18H98V12M52 92V84H80V92M140 38H148V58H140")
		f.box(32, 22, 40, 34, 2)
		f.label(52, 42, "Cama")
		f.box(32, 58, 14, 14, 1)
		f.box(58, 58, 14, 14, 1)
		f.box(108, 20, 28, 16, 1)
		f.box(114, 40, 12, 12, 1)
		f.box(108, 66, 32, 18, 1)
		f.label(186, 22, "1 punto = 25 cm")
		f.label(186, 34, "4 puntos = 1 m")
		f.label(186, 46, "Dentro 16 x 12")
		f.label(186, 58, "Alto 2,5 m")
		f.label(186, 74, "Puerta y 2 ventanas")
		f.label(186, 86, "Sin techo")
	case 55:
		f.cards()
		f.place(13, 13, 0.74, nilePyramid)
		f.line("M12 47q6-4 12 0t12 0t12 0t12 0M11 53H61V10H11Z")
		f.brick(86, 24, 2, "#2674bc")
		f.brick(113, 24, 2, "#2674bc")
		f.box(161, 13, 46, 37, 2)
		f.line("M161 21H207M166 17H185M166 29H189M166 37H189M166 45H189M194 21V50M198 29H203M198 37H203M198 45H203")
		for i, text := range []string{"Pedido / Prompt", "Regla / Rule", "Dato / Fact"} {
			x := 10 + 74*i
			f.box(x, 57, 8, 8, 0)
			f.label(x+32, 63, text)
		}
	}
}

// week12Figure draws the box-and-filter workshop. The child fills the blanks.
func week12Figure(day int, section string) string {
	var f nileFigure
	f.WriteString(`<g fill="none" stroke="#24333b" stroke-width="0.85" stroke-linejoin="round" stroke-linecap="round" font-family="Arial, Liberation Sans, sans-serif">`)
	switch section {
	case "len":
		f.week12Cards(day)
	case "ide":
		f.week12Labels(day)
	case "cie":
		f.week12Filters(day)
	case "mat":
		f.week12MathBox(day)
	case "eng":
		f.week12EnglishBox(day)
	case "ia":
		f.week12ModelBox(day)
	default:
		return ""
	}
	f.WriteString(`</g>`)
	return f.String()
}

func (f *nileFigure) week12Cards(day int) {
	switch day {
	case 57:
		f.box(8, 8, 90, 70, 3)
		f.box(122, 8, 90, 70, 3)
		f.label(53, 22, "A")
		f.label(167, 22, "B")
		f.label(53, 40, "Me gusta")
		f.line("M140 36H196M140 46H190M140 56H176")
	case 58:
		f.box(36, 8, 148, 78, 3)
		f.line("M52 28H168M52 44H140M52 60H120")
		f.label(110, 96, "Titulo, autor, motivo")
	default:
		f.box(8, 8, 90, 70, 3)
		f.box(122, 8, 90, 70, 3)
		f.label(53, 22, "Cuento")
		f.label(167, 22, "Poema")
		f.line("M20 36H86M20 48H70M134 36H200M134 48H180")
	}
}

func (f *nileFigure) week12Labels(day int) {
	f.line("M18 78C18 40 70 40 70 78M28 40C34 18 54 18 60 40")
	f.line("M40 28H52M36 34H48")
	f.box(120, 28, 78, 50, 2)
	f.box(132, 40, 54, 16, 1)
	switch day {
	case 57:
		f.line("M24 58H30M32 58H38M40 58H46M48 58H54")
		f.label(159, 51, "10")
		f.label(44, 92, "Escriba")
		f.label(159, 92, "Vendedor")
	case 58:
		f.label(44, 92, "Cantaro")
		f.label(159, 92, "Caja")
	default:
		f.label(44, 92, "Cantaro")
		f.label(159, 92, "Caja")
	}
}

func (f *nileFigure) week12Filters(day int) {
	switch day {
	case 57:
		f.line("M70 18H150L130 48H90Z")
		f.line("M96 48H124V78H96Z")
		f.dot(100, 30, 3)
		f.dot(118, 34, 3)
		f.dot(108, 40, 2)
		f.line("M100 62H120M102 68H118M106 74H114")
		f.label(110, 94, "Grava arriba")
	case 58:
		f.box(16, 16, 80, 64, 2)
		f.box(124, 16, 80, 64, 2)
		f.line("M28 32H84M28 44H76M28 56H80")
		f.line("M136 32H192M136 44H170")
		f.label(56, 94, "Observado")
		f.label(164, 94, "Supuesto")
	default:
		f.box(16, 18, 80, 60, 2)
		f.box(124, 18, 80, 60, 2)
		f.dot(36, 36, 6)
		f.dot(60, 52, 6)
		f.dot(48, 66, 5)
		f.dot(144, 34, 2)
		f.dot(160, 42, 2)
		f.dot(176, 36, 2)
		f.dot(150, 56, 2)
		f.dot(168, 64, 2)
		f.label(56, 94, "Hueco grande")
		f.label(164, 94, "Hueco chico")
	}
}

func (f *nileFigure) openBox() {
	f.line("M40 62H130V28H40Z")
	f.line("M130 28L158 16H68L40 28")
	f.line("M130 62L158 50V16")
	f.line("M40 28L68 16V50L40 62")
}

func (f *nileFigure) week12MathBox(day int) {
	f.openBox()
	switch day {
	case 57:
		for _, p := range [][2]int{{40, 62}, {130, 62}, {40, 28}, {130, 28}} {
			f.dot(p[0], p[1], 2)
		}
		f.label(99, 90, "Un punto por esquina")
	default:
		f.dot(40, 62, 2)
		f.line("M36 66H48")
		f.label(40, 90, "Cara")
		f.label(150, 90, "Arista")
	}
}

func (f *nileFigure) week12EnglishBox(day int) {
	f.openBox()
	switch day {
	case 57:
		f.line("M42 60H128V30H42Z")
		f.label(99, 90, "Una pared distinta")
	case 58:
		f.line("M36 70H52M70 70H86M110 70H126")
		f.label(99, 90, "1 caja")
	default:
		f.label(99, 90, "1 caja")
	}
}

func (f *nileFigure) week12ModelBox(day int) {
	f.openBox()
	switch day {
	case 57:
		f.line("M42 60H128")
		f.box(96, 40, 22, 16, 1)
		f.line("M104 44H110M104 52H110")
		f.label(99, 90, "Marco 2 x 2")
	case 58:
		f.box(168, 58, 18, 12, 1)
		f.label(177, 84, "Sobra")
	default:
		f.label(99, 90, "Sin tapa")
	}
}
