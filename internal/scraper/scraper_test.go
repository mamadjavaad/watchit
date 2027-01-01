package scraper

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
	"watchit/internal/model"
)

func TestParseHome(t *testing.T) {
	html := `<!DOCTYPE html><html><body>
	<section id="suggested-movies"><div id="cover-suggested-movies" class="splide"><div class="splide__track"><div class="splide__list">
		<div class="splide__slide"><div class="cover"><img src="https://intocdn.top/wp-content/uploads/2025/12/hero1.jpg"></div>
		<div class="container-fluid content"><span>2024</span><a href="https://www.myf2mi.top/series/maxton-hall/" class="stretched-link"><h2>Maxton Hall</h2></a><span><strong>7.5</strong>/10</span></div></div>
	</div></div></div></section>
	<section id="carougsel-posts1" class="list-section splide posts-splide">
		<div class="row mb-4"><div class="col"><p id="carougsel-posts1-title" class="fsz-22 fw-900">فیلم‌های به روز شده</p></div><div class="col-auto"><a href="https://www.myf2mi.top/movies/" class="btn btn-sm btn-outline btn-toPrimary">مشاهده همه</a></div></div>
		<div class="posts splide__list"><div class="splide__slide"><article class="entry">
			<figure class="entry-cover"><img src="data:image/svg+xml;base64,AAA" data-splide-lazy="https://intocdn.top/wp-content/uploads/2026/11/3-2-180x280.jpg">
			<div class="entry-meta"><strong>8.1</strong></div>
			<div class="entry-icons"><i class="icon bg-primary" title="دوبله فارسی"></i><i class="icon" title="زیرنویس چسبیده"></i></div>
			<div class="entry-ganers"><a href="/genres/crime/">جنایی</a><a href="/genres/drama/">درام</a></div></figure>
			<a href="https://www.myf2mi.top/89416/the-only-living-pickpocket/" class="stretched-link"><h2 class="entry-title">The Only Living Pickpocket</h2></a>
			<p class="text-center text-muted fsz-12 mt-2">دوبله فارسی آپدیت شد</p>
		</article></div></div>
	</section></body></html>`

	c := NewClient()
	home := c.ParseHome(html)
	if len(home.Hero) != 1 {
		t.Fatalf("expected 1 hero item, got %d", len(home.Hero))
	}
	if home.Hero[0].Title != "Maxton Hall" || home.Hero[0].Rating != "7.5" || home.Hero[0].Year != "2024" {
		t.Fatalf("unexpected hero item: %+v", home.Hero[0])
	}
	if len(home.Sections) != 1 || len(home.Sections[0].Items) != 1 {
		t.Fatalf("expected 1 section with 1 item, got %+v", home.Sections)
	}
	card := home.Sections[0].Items[0]
	if card.PosterURL != "https://intocdn.top/wp-content/uploads/2026/11/3-2-180x280.jpg" {
		t.Fatalf("unexpected poster url: %s", card.PosterURL)
	}
	if !card.IsDubbed || !card.IsHardsub || card.Type != "movie" || card.Rating != "8.1" {
		t.Fatalf("unexpected card fields: %+v", card)
	}
}

func TestParseSearchJSON(t *testing.T) {
	raw := `[
		{"post_id":0,"title":"Tom","url":"/actors/tom/","type":"","meta_data":"بازیگر"},
		{"post_id":11991,"title":"The <em>Batman</em>","title_fa":"بتمن","url":"/11991/tt1877830/","image":"/wp-content/uploads/2022/05/batman.jpg","rating":8,"year":"2022","type":"post","meta_data":"فیلم - 2022","is_dubbled":true,"is_hardsub":false},
		{"post_id":0,"title":"Tom Botchii","url":"/directors/tom-botchii/","type":"","meta_data":"بازیگر"},
		{"post_id":2001,"title":"Jack Ryan","url":"/series/jack-ryan/","type":"series","meta_data":"سریال - 2018"}
	]`
	c := NewClient()
	items, err := c.ParseSearchJSON([]byte(raw))
	if err != nil {
		t.Fatalf("ParseSearchJSON failed: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 movie/series items (actors filtered out), got %d: %+v", len(items), items)
	}
	it := items[0]
	if it.Title != "The Batman" || it.URL != "https://www.myf2mi.top/11991/tt1877830/" {
		t.Fatalf("unexpected search item: %+v", it)
	}
	if it.PosterURL != "https://intocdn.top/wp-content/uploads/2022/05/batman.jpg" {
		t.Fatalf("unexpected resolved poster url: %s", it.PosterURL)
	}
	if it.Rating != "8" || !it.IsDubbed || it.Type != "movie" {
		t.Fatalf("unexpected flags: %+v", it)
	}
	if items[1].Type != "series" || items[1].Title != "Jack Ryan" {
		t.Fatalf("unexpected series search item: %+v", items[1])
	}
}

func TestParseMovieAndSeriesDetails(t *testing.T) {
	movieHTML := `<section id="post-intro"><img src="https://intocdn.top/banner.jpg" class="coverimg">
		<figure class="entry-poster"><img src="https://intocdn.top/poster.jpg"></figure>
		<h1 class="entry-title">The Batman 2022</h1>
		<a href="https://www.imdb.com/title/tt1877830"><strong>7.8</strong>/10</a>
		<div class="entry-excerpt"><p>داستان فیلم بتمن در شهر گاتهام.</p></div>
		<div class="entry-genres"><a href="/g/action">اکشن</a><a href="/g/crime">جنایی</a></div>
		<div>زمان : 176 دقیقه</div><div>رده‌سنی : PG-13</div>
		<div class="row persons">
			<div class="persons-list"><h3>بازیگران</h3><div class="persons-items">
				<a href="https://www.myf2mi.top/actors/robert-pattinson/" class="person-item"><div class="person-thumb" style="background-image:url(https://intocdn.top/wp-content/uploads/thumbs/rob.jpg)"></div><div class="person-name">Robert Pattinson</div><div class="person-role">Bruce Wayne</div></a>
			</div></div>
			<div class="persons-list"><h3>کارگردان</h3><div class="persons-items">
				<a href="https://www.myf2mi.top/directors/matt-reeves/" class="person-item"><div class="person-thumb" style="background-image:url(/wp-content/uploads/2026/02/unknowen-person.webp)"></div><div class="person-name">Matt Reeves</div></a>
			</div></div>
		</div>
	</section>
	<section id="downloads">
		<div class="download-list dubbled"><p class="title"><span>دوبله فارسی</span></p><ul>
			<li><span class="text">BluRay 1080p</span><span class="text-muted">انکودر :</span> unknown
				<a href="https://cdn.example.top/batman.1080p.mkv" download>دانلود مستقیم</a>
				<a href="https://www.myf2mi.top/11991/?playit=abc" class="require-login">پخش آنلاین</a>
			</li>
		</ul></div>
	</section>
	<section id="related-posts" class="splide posts-splide mt-6">
		<h4 id="related-posts-title">فیلم های پیشنهادی</h4>
		<div class="posts splide__list"><div class="splide__slide"><article class="entry">
			<figure class="entry-cover"><img src="data:image/svg+xml;base64,AAA" data-splide-lazy="https://intocdn.top/wp-content/uploads/2026/11/rel.jpg"></figure>
			<a href="https://www.myf2mi.top/1234/joker/" class="stretched-link"><h2 class="entry-title">Joker 2019</h2></a>
		</article></div></div>
	</section>`

	c := NewClient()
	md := c.ParseDetail("https://www.myf2mi.top/11991/tt1877830/", movieHTML)
	if md.IsSeries || md.Title != "The Batman 2022" || md.Rating != "7.8" || md.BannerURL != "https://intocdn.top/banner.jpg" {
		t.Fatalf("unexpected movie detail: %+v", md)
	}
	if len(md.Cast) != 1 || md.Cast[0].Name != "Robert Pattinson" || md.Cast[0].Role != "Bruce Wayne" || md.Cast[0].PhotoURL != "https://intocdn.top/wp-content/uploads/thumbs/rob.jpg" {
		t.Fatalf("unexpected cast: %+v", md.Cast)
	}
	if len(md.Directors) != 1 || md.Directors[0].Name != "Matt Reeves" {
		t.Fatalf("unexpected directors: %+v", md.Directors)
	}
	if md.RelatedTitle != "فیلم های پیشنهادی" || len(md.Related) != 1 || md.Related[0].Title != "Joker 2019" {
		t.Fatalf("unexpected related items: title=%q items=%+v", md.RelatedTitle, md.Related)
	}
	if md.Plot != "داستان فیلم بتمن در شهر گاتهام." || len(md.MovieGroups) != 1 || len(md.MovieGroups[0].Items) != 1 {
		t.Fatalf("unexpected movie plot/groups: %+v", md)
	}
	if md.MovieGroups[0].Items[0].URL != "https://cdn.example.top/batman.1080p.mkv" {
		t.Fatalf("unexpected download url: %s", md.MovieGroups[0].Items[0].URL)
	}

	modernSeriesHTML := `<section id="post-intro"><h1 class="entry-title">Tulsa King 2022</h1></section>
	<section id="downloads">
		<div class="download-season"><button>فصل اول زیرنویس فارسی <span class="btn btn-lighten btn-primary">به اتمام رسیده</span></button>
			<div class="download-list hardsub"><p class="title"><span>زیرنویس فارسی چسبیده بدون حذفیات</span></p><ul>
				<li class="bg-body">
					<div class="row g-3 p-3 align-items-center">
						<div class="col-6"><span class="text-muted">تعداد قسمت‌ها :</span> 9</div>
						<div class="col-12"><span>کیفیت :</span> <span class="text" dir="ltr">WEB-DL 1080p 10bit x265</span></div>
						<div class="col-6"><span class="text-muted">انکودر :</span> PSA</div>
					</div>
					<div class="series-downloaditems">
						<div class="d-flex">
							<a class="require-login" href="https://www.myf2mi.top/series/tulsa-king/?playit=123">play</a>
							<a href="#" onclick="handleDownloadClick('https://cdn.example.top/Tulsa.S01E01.1080p.mkv');return false;">KMPlayer</a>
							<a href="https://cdn.example.top/Tulsa.S01E01.1080p.mkv">قسمت 01</a>
						</div>
						<div class="d-flex">
							<a href="https://cdn.example.top/Tulsa.S01E02.1080p.mkv">قسمت 02</a>
						</div>
					</div>
				</li>
				<li class="bg-body">
					<div class="row g-3 p-3 align-items-center">
						<div class="col-6"><span class="text-muted">تعداد قسمت‌ها :</span> 9</div>
						<div class="col-12"><span>کیفیت :</span> <span class="text" dir="ltr">WEB-DL 720p</span></div>
						<div class="col-6"><span class="text-muted">انکودر :</span> Film2Media</div>
					</div>
					<div class="series-downloaditems">
						<a href="https://cdn.example.top/Tulsa.S01E01.720p.mkv">قسمت 01</a>
					</div>
				</li>
			</ul></div>
		</div>
	</section>`

	sd := c.ParseDetail("https://www.myf2mi.top/series/tulsa-king/", modernSeriesHTML)
	if !sd.IsSeries || len(sd.Seasons) != 1 || len(sd.Seasons[0].Groups) != 1 || len(sd.Seasons[0].Groups[0].Items) != 3 {
		t.Fatalf("unexpected modern series detail: %+v", sd)
	}
	if sd.Seasons[0].Groups[0].Items[0].Quality != "WEB-DL 1080p 10bit x265" || sd.Seasons[0].Groups[0].Items[0].Encoder != "PSA" {
		t.Fatalf("expected 1080p quality (not تعداد قسمت‌ها), got: %+v", sd.Seasons[0].Groups[0].Items[0])
	}
	if sd.Seasons[0].Groups[0].Items[2].Quality != "WEB-DL 720p" || sd.Seasons[0].Groups[0].Items[2].Encoder != "Film2Media" {
		t.Fatalf("expected 720p second tier item, got: %+v", sd.Seasons[0].Groups[0].Items[2])
	}

	legacySeriesHTML := `<section id="downloads">
		<div class="modal"><a href="https://www.myf2mi.top/profile/">ورود / ثبت‌نام</a></div>
		<div class="download-season"><button>فصل اول تا ششم</button><div class="series-downloaditems">
			<a href="https://cdn.example.top/xG3m/Serial/Community/S01/">دانلود فصل 1 </a>
			<a href="https://cdn.example.top/xG3m/Serial/Community/S02/">دانلود فصل 2 </a>
		</div></div>
	</section>`
	ls := c.ParseDetail("https://www.myf2mi.top/series/community/", legacySeriesHTML)
	if len(ls.Seasons) != 1 || len(ls.Seasons[0].FolderLinks) != 2 || !ls.Seasons[0].FolderLinks[0].IsFolder {
		t.Fatalf("unexpected legacy series detail (should exclude /profile/ and include 2 season folders): %+v", ls.Seasons)
	}

	dirHTML := `<pre><a href="../">../</a>
	<a href="Community.S01E01.480p.mkv">Community.S01E01.480p.mkv</a>
	<a href="Community.S01E01.Pilot.720p.WEB-DL.x265.HEVC-Y2J.mp4">Community.S01E01.Pilot.720p.WEB-DL.x265.HEVC-Y2..&gt;</a>
	<a href="720p/">720p/</a>
	<a href="subs/">subs/</a></pre>`
	eps, subDirs := parseDirectoryHTML("https://cdn.example.top/xG3m/Serial/Community/S01/", dirHTML)
	if len(eps) != 2 {
		t.Fatalf("unexpected directory listing count: %+v", eps)
	}
	if eps[0].Label != "قسمت 01" || eps[0].Quality != "480p" {
		t.Fatalf("expected clean ep 01 480p, got: %+v", eps[0])
	}
	if eps[1].Label != "قسمت 01" || eps[1].Quality != "720p x265" {
		t.Fatalf("expected clean ep 01 720p x265, got: %+v", eps[1])
	}
	if len(subDirs) != 2 || subDirs[0].Label != "720p" {
		t.Fatalf("expected 2 subDirs detected (720p, subs), got: %+v", subDirs)
	}

	placeholderHTML := `<section id="post-intro">
		<h1 class="entry-title">Unknown Film</h1>
		<a href="https://www.imdb.com/title/tt0000001"><strong>-</strong>/10</a>
		<span class="feedback-satisfaction">0%</span>
		<div>زمان : -</div>
		<div>رده‌سنی : نامشخص</div>
		<div>کشور سازنده :</span> .-.</div>
	</section>`
	ph := c.ParseDetail("https://www.myf2mi.top/9999/unknown/", placeholderHTML)
	if ph.Rating != "" || ph.Satisfaction != "" || ph.Runtime != "" || ph.AgeRating != "" || ph.Country != "" {
		t.Fatalf("expected placeholder metadata to be sanitized to empty, got: %+v", ph)
	}
}

func TestParseFDLMovieAndSeriesDownloads(t *testing.T) {
	c := NewClient()

	// 1. Modern .fdl Movie (tabbed HTML + audio-only .mka tab filtered out)
	fdlMovieHTML := `<section id="post-intro"><h1 class="entry-title">Wildwood 2026</h1></section>
	<section id="downloads">
		<div class="fdl">
			<div class="fdl-top">
				<div class="fdl-tabs" role="tablist">
					<button type="button" role="tab" class="fdl-tab" id="fdl-t-dub" data-type="dub" aria-controls="fdl-p-dub">دوبله فارسی</button>
					<button type="button" role="tab" class="fdl-tab" id="fdl-t-sub" data-type="sub" aria-controls="fdl-p-sub">زیرنویس چسبیده</button>
					<button type="button" role="tab" class="fdl-tab" id="fdl-t-more" data-type="more" aria-controls="fdl-p-more">صوت دوبله</button>
				</div>
			</div>
			<div class="fdl-list" role="tabpanel" id="fdl-p-dub" aria-labelledby="fdl-t-dub">
				<section class="fdl-q">
					<h3 class="fdl-qname"><span class="fdl-ltr">4K</span></h3>
					<div>
						<div class="fdl-row">
							<div><div class="fdl-spec"><span class="fdl-ltr">WEB-DL · x265 · 10bit</span></div></div>
							<div class="fdl-size">۴٫۸ گیگابایت</div>
							<div class="fdl-acts">
								<a class="fdl-btn fdl-main" href="https://cdn.example.top/Wildwood.2160p.mkv?v=123" download>دانلود</a>
								<a class="fdl-btn fdl-line require-login" href="https://www.myf2mi.top/89427/?playit=f1">پخش آنلاین</a>
							</div>
						</div>
					</div>
				</section>
			</div>
			<div class="fdl-list" role="tabpanel" id="fdl-p-sub" aria-labelledby="fdl-t-sub">
				<section class="fdl-q">
					<h3 class="fdl-qname"><span class="fdl-ltr">1080p</span></h3>
					<div>
						<div class="fdl-row">
							<div><div class="fdl-spec"><span class="fdl-ltr">WEB-DL · x264</span></div></div>
							<div class="fdl-size">۲٫۴ گیگابایت</div>
							<div class="fdl-acts">
								<a class="fdl-btn fdl-main" href="https://cdn.example.top/Wildwood.1080p.Sub.mkv?v=456" download>دانلود</a>
							</div>
						</div>
					</div>
				</section>
			</div>
			<div class="fdl-list" role="tabpanel" id="fdl-p-more" aria-labelledby="fdl-t-more">
				<section class="fdl-q">
					<h3 class="fdl-qname fdl-word">فقط صدا</h3>
					<div>
						<div class="fdl-row">
							<div><div class="fdl-spec">دوبله سورن</div></div>
							<div class="fdl-size">۲۹۷ مگابایت</div>
							<div class="fdl-acts">
								<a class="fdl-btn fdl-main" href="https://cdn.example.top/Wildwood.Audio.mka?v=789" download>دانلود</a>
							</div>
						</div>
					</div>
				</section>
			</div>
		</div>
	</section>`

	mv := c.ParseDetail("https://www.myf2mi.top/89427/wildwood-2026/", fdlMovieHTML)
	if mv.IsSeries {
		t.Fatalf("expected movie, got series")
	}
	if len(mv.MovieGroups) != 2 {
		t.Fatalf("expected 2 playable movie groups (dub + sub, excluding .mka), got %d: %+v", len(mv.MovieGroups), mv.MovieGroups)
	}
	if mv.MovieGroups[0].Kind != "dubbed" || mv.MovieGroups[0].Title != "دوبله فارسی" || len(mv.MovieGroups[0].Items) != 1 {
		t.Fatalf("unexpected dub group: %+v", mv.MovieGroups[0])
	}
	if mv.MovieGroups[0].Items[0].Quality != "4K WEB-DL x265 10bit" || mv.MovieGroups[0].Items[0].Size != "۴٫۸ گیگابایت" {
		t.Fatalf("unexpected dub item: %+v", mv.MovieGroups[0].Items[0])
	}
	if mv.MovieGroups[1].Kind != "hardsub" || mv.MovieGroups[1].Items[0].URL != "https://cdn.example.top/Wildwood.1080p.Sub.mkv?v=456" {
		t.Fatalf("unexpected sub group: %+v", mv.MovieGroups[1])
	}

	// 2. Modern .fdl Multi-Season Series (Community style: note=[], none type)
	fdlMultiSeasonHTML := `<section id="post-intro"><h1 class="entry-title">Community 2009</h1></section>
	<section id="downloads">
		<div class="fdl">
			<div class="fdl-seasons">
				<button type="button" class="fdl-season" data-season="0">فصل ۱</button>
				<button type="button" class="fdl-season" data-season="1">فصل ۲</button>
			</div>
			<div class="fdl-tabs">
				<button type="button" role="tab" class="fdl-tab" data-type="none">بدون زیرنویس</button>
			</div>
			<script type="application/json">{"base":{"1":"https://cdn.example.top/xG3m/"},"seasons":[
				{"types":{"none":[
					{"q":"360p","spec":"x264","eps":[[1,1,0,80,24,1,"Serial/Community/S01/Community.S01E01.480p.mkv",101],[2,3,0,150,42,1,"Serial/Community/S01/Community.S01E02-03.480p.mkv",102]]},
					{"q":"720p","spec":"WEB-DL x265","eps":[[1,1,0,151,25,1,"Serial/Community/S01/Community.S01E01.720p.mp4",103]]}
				]},"note":[]},
				{"types":{"none":[
					{"q":"480p","spec":"x264","eps":[[0,0,"قسمت ویژه",220,30,1,"Serial/Community/S02/Special.mkv",201]]}
				]},"note":[]}
			]}</script>
		</div>
	</section>`

	cm := c.ParseDetail("https://www.myf2mi.top/series/community/", fdlMultiSeasonHTML)
	if !cm.IsSeries || len(cm.Seasons) != 2 {
		t.Fatalf("expected 2 seasons for community, got isSeries=%v seasons=%d", cm.IsSeries, len(cm.Seasons))
	}
	if cm.Seasons[0].Title != "فصل ۱" || !cm.Seasons[0].Expanded || len(cm.Seasons[0].Groups) != 1 {
		t.Fatalf("unexpected season 0: %+v", cm.Seasons[0])
	}
	if cm.Seasons[0].Groups[0].Kind != "original" || len(cm.Seasons[0].Groups[0].Items) != 3 {
		t.Fatalf("unexpected season 0 group: %+v", cm.Seasons[0].Groups[0])
	}
	if cm.Seasons[0].Groups[0].Items[0].Label != "قسمت 01" || cm.Seasons[0].Groups[0].Items[0].URL != "https://cdn.example.top/xG3m/Serial/Community/S01/Community.S01E01.480p.mkv" {
		t.Fatalf("unexpected ep 1: %+v", cm.Seasons[0].Groups[0].Items[0])
	}
	if cm.Seasons[0].Groups[0].Items[1].Label != "قسمت 02 و 03" {
		t.Fatalf("expected double episode label, got: %+v", cm.Seasons[0].Groups[0].Items[1])
	}
	if cm.Seasons[1].Title != "فصل ۲" || cm.Seasons[1].Groups[0].Items[0].Label != "قسمت ویژه" {
		t.Fatalf("unexpected season 1 custom label: %+v", cm.Seasons[1])
	}

	// 3. Modern .fdl Single-Season Series (Watchmen style: no .fdl-seasons, dub+sub, note map)
	fdlSingleSeasonHTML := `<section id="post-intro"><h1 class="entry-title">Watchmen 2019</h1></section>
	<section id="downloads">
		<div class="fdl">
			<div class="fdl-tabs">
				<button type="button" role="tab" class="fdl-tab" data-type="dub">دوبله فارسی</button>
				<button type="button" role="tab" class="fdl-tab" data-type="sub">زیرنویس چسبیده</button>
			</div>
			<script type="application/json">{"base":{"4":"https://cdn.example.top/yA3f/"},"seasons":[
				{"types":{
					"dub":[{"q":"1080p","spec":"x264","eps":[[1,1,0,1148,61,4,"Series/Watchmen/Watchmen.S01E01.1080p.Dub.mkv",301]]}],
					"sub":[{"q":"1080p","spec":"x264","eps":[[1,1,0,1093,62,4,"Series/Watchmen/Watchmen.S01E01.1080p.Sub.mkv",302]]}]
				},"note":{"dub":["به اتمام رسیده",""],"sub":["به اتمام رسیده",""]}}
			]}</script>
		</div>
	</section>`

	wm := c.ParseDetail("https://www.myf2mi.top/series/watchmen/", fdlSingleSeasonHTML)
	if !wm.IsSeries || len(wm.Seasons) != 1 {
		t.Fatalf("expected 1 season for watchmen, got %+v", wm.Seasons)
	}
	if wm.Seasons[0].Title != "فصل 1" || wm.Seasons[0].Badge != "به اتمام رسیده" || len(wm.Seasons[0].Groups) != 2 {
		t.Fatalf("unexpected watchmen season: %+v", wm.Seasons[0])
	}
	if wm.Seasons[0].Groups[0].Kind != "dubbed" || wm.Seasons[0].Groups[0].Items[0].Size != "1.1 GB" {
		t.Fatalf("unexpected watchmen dub group: %+v", wm.Seasons[0].Groups[0])
	}
	if wm.Seasons[0].Groups[1].Kind != "hardsub" || wm.Seasons[0].Groups[1].Items[0].URL != "https://cdn.example.top/yA3f/Series/Watchmen/Watchmen.S01E01.1080p.Sub.mkv" {
		t.Fatalf("unexpected watchmen sub group: %+v", wm.Seasons[0].Groups[1])
	}
	if wm.Seasons[0].Groups[0].Items[0].Quality != "1080p" {
		t.Fatalf("expected bogus x264 stripped from Watchmen quality, got %q", wm.Seasons[0].Groups[0].Items[0].Quality)
	}
	if mv.MovieGroups[1].Items[0].Quality != "1080p WEB-DL" {
		t.Fatalf("expected bogus x264 stripped from movie quality, got %q", mv.MovieGroups[1].Items[0].Quality)
	}
}

func TestSanitizeQualityCodec(t *testing.T) {
	cases := []struct {
		q, spec, url, want string
	}{
		{"1080p", "x264", "https://cdn.example/Movie.1080p.mkv", "1080p"},
		{"1080p", "WEB-DL · x264", "https://cdn.example/Movie.1080p.WEB-DL.mkv", "1080p WEB-DL"},
		{"1080p", "WEB-DL · x264", "https://cdn.example/Movie.1080p.WEB-DL.x264.mkv", "1080p WEB-DL x264"},
		{"1080p", "WEB-DL · x264", "https://cdn.example/Movie.1080p.WEB-DL.x265.10bit.mkv", "1080p WEB-DL x265 10bit"},
		{"720p", "BluRay · x265", "https://cdn.example/Movie.720p.BluRay.x265.mkv", "720p BluRay x265"},
	}
	for _, tc := range cases {
		if got := combineFDLQuality(tc.q, tc.spec, tc.url); got != tc.want {
			t.Errorf("combineFDLQuality(%q, %q, %q) = %q, want %q", tc.q, tc.spec, tc.url, got, tc.want)
		}
	}
}

func TestArchivePairingAndIMDbArtwork(t *testing.T) {
	// 1. Pairing Film2Media movie detail with embedded archive by IMDb ID (tt0111161)
	c := NewClient()
	f2mHTML := `<section id="post-intro">
		<h1 class="entry-title">The Shawshank Redemption 1994</h1>
		<a href="https://www.imdb.com/title/tt0111161/"><strong>9.3</strong></a>
	</section>
	<section id="downloads">
		<div class="fdl">
			<div class="fdl-tabs">
				<button type="button" role="tab" class="fdl-tab" data-type="sub">زیرنویس چسبیده</button>
			</div>
			<div class="fdl-list" role="tabpanel" id="fdl-p-sub" aria-labelledby="fdl-t-sub">
				<section class="fdl-q">
					<h3 class="fdl-qname"><span>1080p</span></h3>
					<div class="fdl-row">
						<div class="fdl-spec">BluRay · x264</div>
						<div class="fdl-size">2.5 GB</div>
						<a href="https://cdn.example.top/Shawshank.1080p.mkv">دانلود</a>
					</div>
				</section>
			</div>
		</div>
	</section>`

	det := c.ParseDetail("https://www.myf2mi.top/100/shawshank/", f2mHTML)
	if det.IMDbID != "tt0111161" {
		t.Fatalf("expected IMDbID tt0111161, got %q", det.IMDbID)
	}
	if len(det.MovieGroups) != 1 || len(det.MovieGroups[0].Items) != 1 {
		t.Fatalf("expected 1 group with 1 item before merge, got %+v", det.MovieGroups)
	}

	// Simulate FetchDetail pairing
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/100/shawshank/":
			_, _ = w.Write([]byte(f2mHTML))
		case "/poster/medium/tt0111161/img":
			w.WriteHeader(http.StatusOK)
		case "/background/medium/tt0111161/img":
			w.WriteHeader(http.StatusNotFound)
		case "/suggestion/t/tt0111161.json":
			_, _ = w.Write([]byte(`{"d":[{"id":"tt0111161","i":{"imageUrl":"https://m.media-amazon.com/images/test.jpg"}}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	origMeta, origSug := metahubBaseDefault, imdbSugBaseDefault
	metahubBaseDefault = srv.URL
	imdbSugBaseDefault = srv.URL
	defer func() {
		metahubBaseDefault = origMeta
		imdbSugBaseDefault = origSug
	}()

	c.baseURL = srv.URL
	c.fallbackBases = []string{srv.URL}
	c.dynamicURL = ""
	c.recordKnownHost(srv.URL)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	paired, err := c.FetchDetail(ctx, srv.URL+"/100/shawshank/")
	if err != nil {
		t.Fatalf("FetchDetail paired failed: %v", err)
	}
	// Should now have both hardsub (with extra archive qualities like x265/720p/480p) AND dubbed group from archive
	if len(paired.MovieGroups) < 2 {
		t.Fatalf("expected >=2 groups after archive pairing (hardsub + dubbed), got %d", len(paired.MovieGroups))
	}
	if len(paired.MovieGroups[0].Items) < 3 {
		t.Fatalf("expected extra archive qualities merged into hardsub group, got %d items", len(paired.MovieGroups[0].Items))
	}

	// 2. Archive-only detail page via archive://tt0111161
	archDet, err := c.FetchDetail(ctx, "archive://tt0111161")
	if err != nil {
		t.Fatalf("FetchDetail archive:// failed: %v", err)
	}
	if archDet.Title != "The Shawshank Redemption" || archDet.Year != "1994" || archDet.Rating != "9.3" {
		t.Fatalf("unexpected archive detail meta: %+v", archDet)
	}
	if archDet.Plot != "" {
		t.Fatalf("expected empty plot for archive-only item, got %q", archDet.Plot)
	}
	if archDet.PosterURL != srv.URL+"/poster/medium/tt0111161/img" {
		t.Fatalf("expected metahub poster URL, got %q", archDet.PosterURL)
	}
	if archDet.BannerURL != "https://m.media-amazon.com/images/test.jpg" {
		t.Fatalf("expected IMDb fallback banner URL when metahub background 404s, got %q", archDet.BannerURL)
	}
	if len(archDet.MovieGroups) < 2 {
		t.Fatalf("expected archive movie groups, got %d", len(archDet.MovieGroups))
	}

	// 3. Dual-source search deduplication & archive-only results
	f2mSearch := []model.SearchItem{
		{Title: "The Shawshank Redemption", Year: "1994", URL: "https://www.myf2mi.top/100/tt0111161/"},
	}
	merged := mergeSearchWithArchive(f2mSearch, "shawshank")
	if len(merged) == 0 || merged[0].URL != "https://www.myf2mi.top/100/tt0111161/" {
		t.Fatalf("expected Film2Media result first, got %+v", merged)
	}
	for _, it := range merged[1:] {
		if it.URL == "archive://tt0111161" {
			t.Fatalf("expected tt0111161 deduplicated against Film2Media result")
		}
	}

	archOnly := mergeSearchWithArchive(nil, "shawshank")
	if len(archOnly) == 0 || archOnly[0].URL != "archive://tt0111161" || archOnly[0].PosterURL == "" {
		t.Fatalf("expected archive-only search item with IMDb poster, got %+v", archOnly)
	}
}

func TestLiveSiteSmoke(t *testing.T) {
	if os.Getenv("WATCHIT_LIVE") != "1" {
		t.Skip("set WATCHIT_LIVE=1 to run live site smoke test")
	}
	c := NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	home, err := c.FetchHome(ctx)
	if err != nil {
		t.Fatalf("FetchHome failed: %v", err)
	}
	if len(home.Hero) == 0 || len(home.Sections) == 0 {
		t.Fatalf("expected non-empty hero & sections, got hero=%d sections=%d", len(home.Hero), len(home.Sections))
	}
	t.Logf("Home: %d hero items, %d sections (first: %q with %d items)", len(home.Hero), len(home.Sections), home.Sections[0].Title, len(home.Sections[0].Items))

	sr, err := c.Search(ctx, "batman")
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if len(sr) == 0 {
		t.Fatalf("expected search results for batman")
	}
	t.Logf("Search 'batman': %d results (first: %q -> %s)", len(sr), sr[0].Title, sr[0].URL)

	det, err := c.FetchDetail(ctx, "https://www.myf2mi.top/11991/tt1877830/")
	if err != nil {
		t.Fatalf("FetchDetail movie failed: %v", err)
	}
	if det.BannerURL == "" || det.Plot == "" || len(det.MovieGroups) == 0 || len(det.Cast) == 0 || len(det.Related) == 0 {
		t.Fatalf("missing movie fields: banner=%q plotLen=%d groups=%d cast=%d related=%d", det.BannerURL, len(det.Plot), len(det.MovieGroups), len(det.Cast), len(det.Related))
	}
	t.Logf("Movie detail: %q, rating=%s, %d groups, %d cast, %d related (%q)", det.Title, det.Rating, len(det.MovieGroups), len(det.Cast), len(det.Related), det.RelatedTitle)

	ser, err := c.FetchDetail(ctx, "https://www.myf2mi.top/series/tulsa-king/")
	if err != nil {
		t.Fatalf("FetchDetail series failed: %v", err)
	}
	if !ser.IsSeries || len(ser.Seasons) == 0 || len(ser.Cast) == 0 || len(ser.Related) == 0 {
		t.Fatalf("missing series fields: isSeries=%v seasons=%d cast=%d related=%d", ser.IsSeries, len(ser.Seasons), len(ser.Cast), len(ser.Related))
	}
	t.Logf("Series detail: %q, %d seasons, %d cast, %d related", ser.Title, len(ser.Seasons), len(ser.Cast), len(ser.Related))
}

