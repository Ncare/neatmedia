package douban

import "testing"

func TestParseSubjectHTML(t *testing.T) {
	sample := `<!DOCTYPE html><html><head>
<script type="application/ld+json">
{
  "name": "星际穿越 Interstellar",
  "image": "https://img1.doubanio.com/view/photo/s_ratio_poster/public/p2614988097.jpg",
  "datePublished": "2014-11-12",
  "genre": ["剧情", "科幻", "冒险"],
  "duration": "PT2H49M",
  "description": "近未来的地球黄沙遍野。",
  "director": [{"name": "克里斯托弗·诺兰 Christopher Nolan"}],
  "actor": [{"name": "马修·麦康纳 Matthew McConaughey"}, {"name": "安妮·海瑟薇 Anne Hathaway"}],
  "aggregateRating": {"ratingValue": "9.4", "ratingCount": "2000000"}
}
</script>
</head><body>
<span class="pl">制片国家/地区:</span> 美国 / 英国<br/>
<span class="pl">IMDb:</span> tt0816692<br/>
</body></html>`

	sub, err := ParseSubjectHTML("1889243", sample)
	if err != nil {
		t.Fatalf("ParseSubjectHTML: %v", err)
	}
	if sub.Title != "星际穿越" || sub.OriginalTitle != "Interstellar" || sub.Year != 2014 || sub.Runtime != 169 {
		t.Fatalf("basic fields mismatch: %+v", sub)
	}
	if sub.Rating != 9.4 || sub.IMDbID != "tt0816692" || len(sub.Directors) != 1 || sub.Directors[0] != "克里斯托弗·诺兰" {
		t.Fatalf("extended fields mismatch: %+v", sub)
	}
	if len(sub.Actors) != 2 || sub.Actors[0] != "马修·麦康纳" || len(sub.Countries) != 2 {
		t.Fatalf("cast/countries mismatch: %+v", sub)
	}
}
