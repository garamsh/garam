package contacts_test

// The language an introduction is written in.
const (
	korean = iota
	english
	both
)

// domain is one duty: what an introduction says of it in either
// language, and what somebody types who looks for it.
type domain struct {
	ko, en string
	// same is the introduction's own words in another form, para other
	// words of its language, cross the other language, and trouble what
	// went wrong and not the duty.
	same, para, cross, trouble string
	lang                       int
}

var domains = []domain{
	{"결제 오류와 중복 청구를 확인합니다. 결제가 실패하면 연락하세요.", "Looks into failed payments and double charges", "결제오류 담당", "카드 승인 실패 봐주는 사람", "payment error owner", "돈이 두 번 빠져나갔어요", korean},
	{"환불 요청을 심사하고 처리합니다.", "Reviews and issues refunds", "환불 처리 담당자", "반품 대금 돌려주는 곳", "refund requests", "주문 취소했는데 입금이 안 돼요", korean},
	{"세금계산서를 발행하고 정산 내역을 맞춥니다.", "Issues tax invoices and reconciles settlements", "세금 계산서 발행", "월말 정산 담당", "tax invoice", "거래처가 계산서를 못 받았대요", korean},
	{"Triages production incidents and runs the on-call rota", "Triages production incidents and runs the on-call rota", "production incident triage", "who is on call for outages", "장애 대응 담당", "the site is down", english},
	{"Kubernetes 클러스터를 운영하고 노드 장애를 처리합니다.", "Runs the Kubernetes clusters and handles node failures", "쿠버네티스 클러스터 운영", "노드 관리하는 사람", "kubernetes cluster admin", "파드가 계속 재시작돼요", both},
	{"Reviews pull requests of the Go services", "Reviews pull requests of the Go services", "pull request review for Go", "code reviewer golang", "코드 리뷰 담당", "can someone look at my PR", english},
	{"채용 공고를 올리고 지원자 면접 일정을 잡습니다.", "Posts job openings and schedules interviews", "채용 면접 일정", "신규 입사자 뽑는 팀", "recruiting interview schedule", "개발자를 한 명 더 뽑고 싶어요", korean},
	{"연차와 휴가 신청을 승인합니다.", "Approves leave and vacation requests", "휴가 신청 승인", "쉬는 날 신청 어디에", "vacation approval", "다음 주에 쉬고 싶어요", korean},
	{"급여 명세서와 4대 보험을 담당합니다.", "Handles payslips and social insurance", "급여명세서 문의", "월급 관련 담당", "payroll", "이번 달 월급이 덜 들어왔어요", korean},
	{"Answers questions about contracts and NDAs", "Answers questions about contracts and NDAs", "NDA contract questions", "legal agreement review", "계약서 검토 담당", "a client sent us terms to sign", english},
	{"개인정보 처리방침과 정보 삭제 요청을 담당합니다.", "Owns the privacy policy and data deletion requests", "개인정보 삭제 요청", "프라이버시 담당자", "privacy data deletion", "고객이 자기 정보를 지워 달래요", korean},
	{"Investigates security reports and rotates leaked keys", "Investigates security reports and rotates leaked keys", "leaked key rotation", "vulnerability report contact", "보안 사고 신고", "I pushed a token to git", english},
	{"고객 문의에 답하고 불만을 담당 팀에 넘깁니다.", "Answers customer enquiries and routes complaints", "고객문의 응대", "CS 상담 담당", "customer support", "손님이 화가 많이 났어요", korean},
	{"Translates product copy between Korean and English", "Translates product copy between Korean and English", "translate copy to English", "localization of UI strings", "번역 담당", "this sentence sounds odd in Korean", english},
	{"회의실 예약과 사무실 비품을 관리합니다.", "Books meeting rooms and keeps office supplies", "회의실 예약", "사무용품 신청", "meeting room booking", "모니터 받침대가 필요해요", korean},
	{"출장 항공권과 숙소를 예약합니다.", "Books flights and hotels for business trips", "출장 항공권 예약", "비행기표 끊어 주는 봇", "business travel booking", "도쿄에 이틀 다녀와야 해요", korean},
	{"법인카드 한도와 경비 정산을 봅니다.", "Handles company card limits and expense claims", "경비 정산 법인카드", "지출 결의 담당", "expense claims", "식비를 제 카드로 냈어요", korean},
	{"Builds dashboards and answers data questions with SQL", "Builds dashboards and answers data questions with SQL", "SQL dashboard", "analytics report maker", "데이터 분석 담당", "how many users signed up last week", english},
	{"광고 캠페인을 집행하고 전환율을 분석합니다.", "Runs ad campaigns and analyses conversion", "광고 캠페인 전환율", "마케팅 집행 담당", "ad campaign manager", "페이스북 광고비가 너무 많이 나가요", korean},
	{"Writes release notes and announces new versions", "Writes release notes and announces new versions", "release notes writer", "changelog author", "릴리스 노트 담당", "what changed in the last version", english},
	{"배송 지연과 분실을 추적합니다.", "Tracks late and lost deliveries", "배송지연 추적", "택배 문제 담당", "late delivery tracking", "물건이 2주째 안 와요", korean},
	{"재고 수량을 맞추고 발주를 넣습니다.", "Counts stock and places purchase orders", "재고 발주 담당", "상품 수량 관리", "inventory stock", "창고에 물건이 떨어졌어요", korean},
	{"Maintains the design system and its components", "Maintains the design system and its components", "design system components", "UI kit owner", "디자인 시스템 담당", "which button should I use", english},
	{"로그인과 비밀번호 재설정 문제를 해결합니다.", "Fixes sign-in and password reset problems", "로그인 문제 비밀번호 재설정", "계정 접속 담당", "login password reset", "아이디를 잊어버렸어요", both},
	{"Onboards new employees and sets up their laptops", "Onboards new employees and sets up their laptops", "new employee onboarding", "laptop setup for a joiner", "신규 입사자 노트북 지급", "I start on Monday, what do I need", english},
	{"데이터베이스 백업과 복구를 담당합니다.", "Backs up and restores the databases", "DB 백업 복구", "데이터베이스 관리자", "database backup restore", "테이블을 실수로 지웠어요", both},
	{"Tests the mobile app before each release", "Tests the mobile app before each release", "mobile app testing", "QA for iOS and Android", "모바일 앱 테스트 담당", "the app crashes on my phone", english},
	{"언론 보도자료를 쓰고 기자 문의에 답합니다.", "Writes press releases and answers reporters", "보도자료 기자 문의", "홍보팀 언론 담당", "press release", "신문사에서 전화가 왔어요", korean},
	{"제휴 제안을 검토하고 파트너사와 협의합니다.", "Reviews partnership offers and talks to partners", "제휴 제안 검토", "협력사 담당", "partnership", "같이 일해 보자는 회사가 있어요", korean},
	{"Monitors cloud spend and cuts unused resources", "Monitors cloud spend and cuts unused resources", "cloud spend monitoring", "AWS cost owner", "클라우드 비용 담당", "our bill doubled this month", english},
	{"사내 교육 과정을 만들고 수료를 관리합니다.", "Makes internal training courses and tracks completion", "사내교육 과정", "직원 연수 담당", "training course", "성희롱 예방 강의 언제까지 들어야 하나요", korean},
	{"Keeps the CI pipelines green and speeds up builds", "Keeps the CI pipelines green and speeds up builds", "CI pipeline builds", "continuous integration maintainer", "빌드 파이프라인 담당", "my build has been queued for an hour", english},
	{"구독 해지와 요금제 변경을 처리합니다.", "Handles plan changes and cancellations", "구독 해지 요금제 변경", "멤버십 취소 담당", "subscription cancel plan", "더 싼 걸로 바꾸고 싶어요", korean},
	{"Answers questions about the public API and its SDKs", "Answers questions about the public API and its SDKs", "public API SDK questions", "developer relations", "API 문의 담당", "I get a 403 from your endpoint", english},
	{"이용약관 위반과 스팸 계정을 제재합니다.", "Acts on terms violations and spam accounts", "스팸 계정 제재", "악성 이용자 신고", "spam abuse report", "누가 욕설 댓글을 계속 달아요", korean},
	{"Plans the product roadmap and collects feature requests", "Plans the product roadmap and collects feature requests", "feature request roadmap", "product manager", "기능 요청 제품 로드맵", "it would be nice to have dark mode", english},
	{"네트워크와 VPN 접속을 관리합니다.", "Manages the network and VPN access", "VPN 접속 네트워크", "사내망 연결 담당", "vpn network access", "집에서 회사 서버에 안 들어가져요", both},
	{"Prepares the board report and the quarterly forecast", "Prepares the board report and the quarterly forecast", "quarterly forecast board report", "financial planning", "분기 재무 보고 담당", "how much runway do we have", english},
	{"사진과 영상을 편집해 소셜 채널에 올립니다.", "Edits photos and videos for social channels", "영상 편집 소셜 채널", "인스타그램 콘텐츠 제작", "video editing social", "유튜브 썸네일이 필요해요", korean},
	{"Watches error rates and tunes the search engine", "Watches error rates and tunes the search engine", "search engine tuning", "relevance engineer", "검색 품질 담당", "results come back in the wrong order", english},
}

// What the other entries do, in the common words of the duties above.
var fillKo = []string{"일정 조율", "문서 정리", "회의록 작성", "주간 보고 정리", "설문 조사", "행사 준비", "자료 조사", "번호표 관리", "시설 점검", "도서 대출", "사내 방송", "명함 제작", "주차 등록", "식단 안내", "우편물 분류", "동호회 지원", "매장 진열", "품질 검수", "원가 계산", "특허 조사", "현장 안전 점검", "통역 지원", "설비 수리", "생산 계획", "협력 업체 방문 안내", "화면 녹화 정리", "표준 문서 관리", "지도 제작", "음원 관리", "실험 기록"}
var fillEn = []string{"meeting notes", "weekly status reports", "document filing", "survey design", "event planning", "market research", "facility checks", "library loans", "lab records", "patent search", "safety inspection", "interpretation", "equipment repair", "production planning", "map making", "audio library", "store display", "quality inspection", "cost estimation", "visitor guide", "diagram drawing", "glossary upkeep", "archive scanning", "seating plan", "newsletter layout"}
var products = []string{"스토어", "허브", "코워크", "콘솔", "물류", "모바일", "해외사업", "연구소", "대전공장", "부산지점", "Atlas", "Orion", "Nimbus", "Harbor", "Lumen", "Sierra", "Quartz", "Falcon", "Maple", "Delta"}
