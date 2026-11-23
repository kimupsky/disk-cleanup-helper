package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

const (
	SAFE = iota
	CAUTION
	KEEP
	PERSONAL
	UNKNOWN
)

var levelName = [5]string{"삭제 가능", "확인 후 삭제", "삭제 금지", "개인 파일", "미확인"}

const MB = int64(1024 * 1024)

var homeDir, homeN string

func init() {
	homeDir, _ = os.UserHomeDir()
	homeN = strings.TrimRight(strings.ToLower(strings.ReplaceAll(homeDir, `\`, "/")), "/")
}

// norm: 규칙 비교용 경로 (소문자, '/' 구분자, 내 홈 폴더는 '~')
func norm(p string) string {
	low := strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
	if len(low) > 1 {
		low = strings.TrimRight(low, "/")
	}
	if homeN != "" && (low == homeN || strings.HasPrefix(low, homeN+"/")) {
		low = "~" + low[len(homeN):]
	}
	return low
}

type Rule struct {
	rx      *regexp.Regexp
	Level   int
	Kind    string
	Desc    string
	Advice  string
	Inherit bool // 하위 폴더도 같은 판단
	Cand    bool // '정리 후보'에 표시
	Generic bool // 이름만 보고 판단 → '삭제 금지' 폴더 안에서는 적용 안 함

	DelMode   string // folder: 폴더째 휴지통 | contents: 안의 내용만 비움 | none: 막음
	NoDelTree bool   // 하위 폴더까지 삭제를 막음
	Why       string // 막은 이유
}

func R(p string, lv int, kind, desc, adv string, flags ...string) *Rule {
	r := &Rule{rx: regexp.MustCompile(p), Level: lv, Kind: kind, Desc: desc, Advice: adv, Inherit: true, Cand: lv == SAFE, DelMode: "folder"}
	for _, f := range flags {
		switch f {
		case "noinherit":
			r.Inherit = false
		case "cand":
			r.Cand = true
		case "nocand":
			r.Cand = false
		case "generic":
			r.Generic = true
		}
	}
	return r
}

const (
	personalAdv = "내 파일입니다. 필요 없는 것만 직접 확인해서 지우거나, 외장 디스크·클라우드로 옮기세요. " +
		"'큰 파일' 탭에서 큰 파일부터 보면 빠릅니다."
	cacheDesc   = "프로그램이 속도를 높이려고 저장해 둔 임시 데이터입니다. 지워도 필요하면 다시 만들어집니다."
	cacheAdv    = "해당 프로그램을 종료한 뒤 폴더 안의 내용을 지우면 됩니다. 프로그램 안에 '캐시 삭제' 기능이 있으면 그것을 쓰는 것이 가장 안전합니다."
	browserDesc = "북마크, 저장된 비밀번호, 방문 기록, 확장 프로그램, 캐시가 함께 들어 있습니다."
	browserAdv  = "폴더를 지우면 로그인 정보와 북마크가 사라질 수 있습니다. 브라우저 설정 → [인터넷 사용 기록 삭제] → " +
		"'캐시된 이미지 및 파일'만 골라 지우세요."
)

var rules = applyDelPolicy(buildRules())

func buildRules() []*Rule {
	D := `^[a-z]:`
	return []*Rule{
		// ===================== Windows 시스템 =====================
		R(D+`/windows/temp$`, SAFE, "Windows 임시 파일",
			"Windows와 설치 프로그램이 작업 중에 만든 임시 파일입니다.",
			"지워도 됩니다. [설정 → 시스템 → 저장소 → 임시 파일]에서 정리하는 것이 가장 쉽습니다."),
		R(D+`/windows/softwaredistribution/download$`, SAFE, "Windows 업데이트 다운로드 파일",
			"이미 설치를 마친 Windows 업데이트 파일이 남아 있는 곳입니다.",
			"[디스크 정리 → 시스템 파일 정리 → 'Windows 업데이트 정리']로 지우세요. 업데이트가 진행 중일 때는 건드리지 마세요."),
		R(D+`/windows/softwaredistribution$`, CAUTION, "Windows 업데이트 작업 폴더",
			"Windows 업데이트가 사용하는 폴더입니다.",
			"통째로 지우지 마세요. 정리 대상은 하위의 'Download' 폴더뿐입니다.", "nocand"),
		R(D+`/windows/winsxs$`, KEEP, "Windows 구성 요소 저장소 (WinSxS)",
			"Windows 기능과 업데이트 구성 요소가 저장된 곳입니다. 같은 파일을 여러 곳이 공유(하드 링크)해서 실제 차지하는 용량보다 크게 보입니다.",
			"절대 직접 지우지 마세요. [디스크 정리 → 시스템 파일 정리]를 쓰거나, 관리자 명령 프롬프트에서 "+
				"'Dism /Online /Cleanup-Image /StartComponentCleanup' 을 실행하면 안전하게 줄어듭니다."),
		R(D+`/windows/installer$`, KEEP, "Windows Installer 캐시",
			"설치된 프로그램의 설치·업데이트·제거 정보(.msi, .msp)가 들어 있습니다.",
			"지우면 프로그램을 업데이트하거나 제거할 수 없게 될 수 있습니다. 직접 지우지 마세요."),
		R(D+`/windows/(minidump|livekernelreports)$`, SAFE, "시스템 오류 덤프",
			"블루스크린이나 드라이버 오류가 났을 때 기록된 진단 파일입니다.",
			"오류 원인을 분석할 계획이 없다면 지워도 됩니다. [디스크 정리]의 '시스템 오류 메모리 덤프 파일'로도 지울 수 있습니다."),
		R(D+`/windows/(logs|panther)$`, CAUTION, "Windows 로그",
			"Windows 동작·설치 기록입니다.",
			"보통 크지 않습니다. 크다면 [디스크 정리]로 정리하세요. 직접 지울 필요는 거의 없습니다.", "nocand"),
		R(D+`/windows/prefetch$`, CAUTION, "프리페치",
			"프로그램 실행 속도를 높이려고 Windows가 남기는 기록입니다.",
			"지워도 다시 만들어지고 공간 이득이 거의 없으니 그대로 두세요.", "nocand"),
		R(D+`/windows$`, KEEP, "Windows 운영체제",
			"Windows가 설치된 폴더입니다. 컴퓨터가 켜지고 동작하는 데 필요한 파일이 들어 있습니다.",
			"직접 지우지 마세요. 공간이 필요하면 [시작 → '디스크 정리' 검색 → 시스템 파일 정리]를 사용하세요."),
		R(D+`/windows\.old$`, SAFE, "이전 Windows 설치본",
			"Windows를 업그레이드한 뒤 남은 이전 버전입니다. 수십 GB인 경우가 많습니다.",
			"[디스크 정리 → 시스템 파일 정리 → '이전 Windows 설치']를 체크해서 지우세요. 탐색기에서 직접 지우면 권한 오류가 납니다. "+
				"지우고 나면 이전 Windows로 되돌릴 수 없습니다."),
		R(D+`/\$windows\.~(bt|ws)$`, SAFE, "Windows 업그레이드 임시 파일",
			"Windows 업그레이드 과정에서 만들어진 임시 설치 파일입니다.",
			"[디스크 정리 → 시스템 파일 정리 → '임시 Windows 설치 파일']로 지우세요."),
		R(D+`/\$recycle\.bin$`, SAFE, "휴지통",
			"지운 파일이 보관되어 있는 곳입니다.",
			"복구할 파일이 없는지 확인한 뒤, 바탕 화면의 휴지통을 마우스 오른쪽 클릭 → [휴지통 비우기]."),
		R(D+`/system volume information$`, KEEP, "시스템 복원 지점",
			"시스템 복원 지점과 드라이브 정보가 저장된 곳입니다.",
			"직접 지울 수 없고 지우면 안 됩니다. [제어판 → 시스템 → 시스템 보호 → 구성]에서 최대 사용량을 줄이거나 복원 지점을 삭제하세요."),
		R(D+`/(recovery|boot|efi|\$winreagent|\$sysreset)$`, KEEP, "Windows 복구·부팅 파일",
			"Windows 복구 환경과 부팅에 필요한 파일입니다.", "지우지 마세요."),
		R(D+`/program files( \(x86\))?$`, KEEP, "설치된 프로그램",
			"설치된 프로그램의 실행 파일이 들어 있는 곳입니다.",
			"폴더를 직접 지우면 프로그램이 망가지고 찌꺼기가 남습니다. 안 쓰는 프로그램은 [설정 → 앱 → 설치된 앱]에서 '제거'하세요."),
		R(D+`/programdata/package cache$`, CAUTION, "설치 패키지 캐시",
			"Visual Studio, .NET 같은 프로그램의 설치 파일 보관소입니다.",
			"지우면 해당 프로그램의 복구·업데이트·제거가 실패할 수 있어 권장하지 않습니다.", "nocand"),
		R(D+`/programdata/microsoft/windows/wer$`, SAFE, "Windows 오류 보고서",
			"프로그램 오류를 보고하려고 모아 둔 기록입니다.",
			"지워도 됩니다. [설정 → 시스템 → 저장소 → 임시 파일]의 '오류 보고서' 항목."),
		R(D+`/programdata/nvidia corporation/downloader$`, SAFE, "NVIDIA 드라이버 다운로드 파일",
			"NVIDIA 앱이 받아 둔 드라이버 설치 파일입니다.", "드라이버 설치가 끝났다면 지워도 됩니다."),
		R(D+`/programdata$`, CAUTION, "프로그램 공용 데이터 (숨김)",
			"여러 프로그램이 모든 사용자용 설정과 데이터를 저장하는 곳입니다.",
			"통째로 지우지 마세요. 하위의 알려진 캐시 폴더만 정리하세요.", "nocand"),
		R(D+`/(intel|amd|nvidia)$`, CAUTION, "드라이버 설치 파일",
			"드라이버를 설치할 때 압축이 풀린 설치 파일입니다.",
			"드라이버가 정상적으로 설치되었다면 보통 지워도 됩니다.", "cand"),
		R(D+`/msocache$`, CAUTION, "Office 설치 캐시",
			"Microsoft Office 설치 파일 보관소입니다.",
			"지워도 되지만, 나중에 Office를 복구할 때 설치 파일을 다시 받아야 할 수 있습니다.", "cand"),
		R(D+`/users$`, PERSONAL, "사용자 폴더 모음",
			"이 컴퓨터의 모든 사용자 계정 폴더가 들어 있습니다.",
			"하위의 내 계정 폴더를 펼쳐서 무엇이 큰지 살펴보세요.", "noinherit", "nocand"),
		R(D+`/users/(public|default|all users|default user)$`, CAUTION, "공용/기본 사용자 폴더",
			"모든 사용자가 함께 쓰는 폴더, 또는 새 계정을 만들 때 쓰는 기본 틀입니다.",
			"보통 작습니다. 공용 문서·다운로드에 파일이 있을 수 있으니 직접 확인하세요.", "nocand"),
		R(D+`/users/[^/]+$`, PERSONAL, "다른 사용자 계정",
			"이 컴퓨터의 다른 사용자 계정 폴더입니다.",
			"그 사용자의 개인 파일입니다. 계정 자체를 없애려면 [설정 → 계정 → 기타 사용자]에서 제거하세요.", "nocand"),

		// ===================== 내 사용자 폴더 =====================
		R(`^~$`, PERSONAL, "내 사용자 폴더",
			"내 계정의 문서·사진·다운로드와 프로그램 설정이 모두 들어 있는 곳입니다.",
			"통째로 지우면 안 됩니다. 하위 폴더를 펼쳐서 무엇이 큰지 살펴보세요.", "noinherit", "nocand"),
		R(`^~/(documents|문서)/카카오톡 받은 파일$`, PERSONAL, "카카오톡 받은 파일",
			"카카오톡에서 저장한 사진·문서·동영상이 모이는 곳입니다.",
			"필요한 파일만 다른 곳으로 옮기고 나머지는 지워도 됩니다.", "cand"),
		R(`^~/downloads$`, PERSONAL, "다운로드",
			"인터넷에서 받은 파일이 저장되는 곳입니다. 오래된 설치 파일과 압축 파일이 쌓이기 쉽습니다.",
			"설치를 마친 설치 파일(.exe .msi .dmg)과 압축을 이미 푼 .zip 파일은 지워도 됩니다. 문서·사진은 확인 후 정리하세요. "+
				"'큰 파일' 탭과 같이 보면 편합니다.", "cand"),
		R(`^~/(desktop|바탕 화면)$`, PERSONAL, "바탕 화면", "바탕 화면에 놓아 둔 파일입니다.", personalAdv),
		R(`^~/(documents|문서)$`, PERSONAL, "문서",
			"내가 저장한 문서와, 일부 프로그램(게임 저장 파일, 카카오톡 받은 파일 등)이 만든 파일이 있습니다.", personalAdv),
		R(`^~/(pictures|사진)$`, PERSONAL, "사진", "사진과 이미지 파일입니다.", personalAdv),
		R(`^~/(videos|movies|동영상)$`, PERSONAL, "동영상", "동영상 파일입니다. 용량이 크기 쉽습니다.", personalAdv),
		R(`^~/(music|음악)$`, PERSONAL, "음악", "음악 파일입니다.", personalAdv),
		R(`^~/onedrive( - [^/]+)?$`, PERSONAL, "OneDrive (클라우드 동기화)",
			"OneDrive 클라우드와 동기화되는 폴더입니다.",
			"여기서 지우면 클라우드와 다른 기기에서도 지워집니다! 공간만 확보하려면 파일이나 폴더를 오른쪽 클릭 → [공간 확보]를 누르세요(클라우드에만 남김)."),
		R(`^~/library/cloudstorage$`, PERSONAL, "클라우드 드라이브 (Dropbox, Google Drive 등)",
			"클라우드 서비스와 동기화되는 폴더입니다.",
			"여기서 지우면 클라우드에서도 지워집니다. 공간만 확보하려면 각 앱의 '온라인 전용' 기능을 쓰세요."),
		R(`^~/library/mobile documents$`, PERSONAL, "iCloud Drive",
			"iCloud Drive와 동기화되는 파일입니다.",
			"여기서 지우면 iCloud에서도 지워집니다. 공간만 확보하려면 [시스템 설정 → Apple ID → iCloud]에서 'Mac 저장 공간 최적화'를 켜세요."),

		// ===================== Windows 앱 데이터 =====================
		R(`^~/appdata/local/temp$`, SAFE, "사용자 임시 파일 (%TEMP%)",
			"프로그램이 설치·실행 중에 만든 임시 파일입니다. 자주 수 GB씩 쌓입니다.",
			"지워도 됩니다. Win+R → %temp% 입력 → 전체 선택 → 삭제 (사용 중이라 안 지워지는 파일은 건너뛰기). 또는 [설정 → 시스템 → 저장소 → 임시 파일]."),
		R(`^~/appdata/local/microsoft/windows/inetcache$`, SAFE, "인터넷 임시 파일",
			"Windows 구성 요소와 구형 브라우저의 캐시입니다.", "지워도 됩니다. [디스크 정리]의 '임시 인터넷 파일'."),
		R(`^~/appdata/local/microsoft/windows/explorer$`, SAFE, "미리 보기(썸네일) 캐시",
			"탐색기에서 보이는 미리 보기 이미지 캐시입니다.",
			"[디스크 정리]의 '미리 보기 사진'으로 지우세요. 자동으로 다시 만들어집니다."),
		R(`^~/appdata/local/microsoft/windows/wer$`, SAFE, "오류 보고서", "프로그램 오류 보고 기록입니다.", "지워도 됩니다."),
		R(`^~/appdata/local/crashdumps$`, SAFE, "프로그램 충돌 덤프",
			"프로그램이 비정상 종료될 때 남긴 진단 파일입니다.", "지워도 됩니다."),
		R(`^~/appdata/local/(d3dscache|nvidia/dxcache|nvidia/glcache|nvidia corporation/nv_cache|amd/dxcache|amd/glcache|amd/dxccache|amd/vkcache)$`,
			SAFE, "그래픽 셰이더 캐시",
			"게임·그래픽 프로그램을 빨리 띄우려고 만든 셰이더 캐시입니다.",
			"지워도 자동으로 다시 만들어집니다(게임 첫 실행이 잠깐 느릴 수 있음). [디스크 정리]의 'DirectX 셰이더 캐시'."),
		R(`^~/appdata/local/programs$`, KEEP, "사용자 설치 프로그램",
			"VS Code, Discord처럼 내 계정에만 설치된 프로그램이 있는 곳입니다.",
			"직접 지우지 말고 [설정 → 앱 → 설치된 앱]에서 제거하세요."),
		R(`^~/appdata/local/packages/canonicalgroup[^/]*$`, CAUTION, "WSL 리눅스 가상 디스크",
			"WSL(Windows 속 리눅스) 배포판의 가상 디스크(ext4.vhdx)가 들어 있습니다.",
			"폴더를 지우면 리눅스 안의 모든 파일이 사라집니다. 리눅스 안에서 파일을 정리하거나, 안 쓰는 배포판은 'wsl --unregister 배포판이름' 으로 제거하세요.", "cand"),
		R(`^~/appdata/local/packages$`, CAUTION, "Microsoft Store 앱 데이터",
			"스토어에서 설치한 앱의 데이터입니다.",
			"통째로 지우지 마세요. 특정 앱 데이터를 비우려면 [설정 → 앱 → 해당 앱 → 고급 옵션 → 초기화].", "nocand"),
		R(`^~/appdata/local/docker$`, CAUTION, "Docker 데이터",
			"Docker 이미지와 컨테이너가 들어 있는 가상 디스크입니다.",
			"직접 지우지 말고 'docker system prune -a' 로 안 쓰는 이미지를 정리하거나 Docker Desktop의 [Troubleshoot → Clean / Purge data]를 쓰세요.", "cand"),
		R(`^~/appdata/local/npm-cache$|^~/\.npm$`, SAFE, "npm 캐시",
			"Node.js 패키지 다운로드 캐시입니다.",
			"'npm cache clean --force' 로 지우거나 폴더를 지워도 됩니다(필요하면 다시 받음)."),
		R(`^~/appdata/local/(yarn|pnpm-cache|pnpm)$|/pnpm/store$|^~/\.yarn/berry/cache$`, SAFE, "yarn/pnpm 패키지 캐시",
			"자바스크립트 패키지 다운로드 캐시입니다.", "'yarn cache clean' 또는 'pnpm store prune' 으로 정리하세요."),
		R(`^~/appdata/local/pip/cache$`, SAFE, "pip 캐시",
			"파이썬 패키지 다운로드 캐시입니다.", "'pip cache purge' 를 실행하거나 폴더를 지워도 됩니다."),
		R(`^~/appdata/local/(google/chrome|microsoft/edge|naver/naver whale|bravesoftware/brave-browser)/user data$`,
			CAUTION, "브라우저 사용자 데이터", browserDesc, browserAdv, "nocand"),
		R(`^~/library/application support/(google/chrome|microsoft edge|naver/whale|bravesoftware/brave-browser)$`,
			CAUTION, "브라우저 사용자 데이터", browserDesc, browserAdv, "nocand"),
		R(`^~/appdata/(roaming|local)/mozilla/firefox/profiles$`, CAUTION, "파이어폭스 프로필", browserDesc, browserAdv, "nocand"),
		R(`^~/appdata/local/kakao(/kakaotalk)?$|^~/library/containers/com\.kakao\.kakaotalkmac$`, CAUTION, "카카오톡 데이터",
			"카카오톡 대화 데이터와 사진·동영상 캐시가 저장되는 곳입니다.",
			"폴더를 지우면 PC 카카오톡의 대화 내용이 사라질 수 있습니다. 카카오톡 → 설정 → [채팅] → '캐시 데이터 삭제' 기능을 쓰세요.", "cand"),
		R(`^~/appdata/roaming/apple computer/mobilesync/backup$|^~/apple/mobilesync/backup$|^~/library/application support/mobilesync/backup$`,
			CAUTION, "아이폰/아이패드 백업",
			"iTunes 또는 Finder로 만든 기기 백업입니다. 기기 하나당 수십 GB일 수 있습니다.",
			"오래된 기기의 백업은 지워도 됩니다. iTunes [편집 → 환경설정 → 기기] 또는 Finder의 기기 화면 [백업 관리]에서 지우세요. "+
				"현재 쓰는 기기의 최신 백업은 남겨 두세요.", "cand"),
		R(`^~/appdata/(roaming|local)/adobe/common/(media cache files|media cache|peak files)$|^~/library/application support/adobe/common/(media cache files|media cache|peak files)$`,
			SAFE, "Adobe 미디어 캐시",
			"프리미어 프로·애프터 이펙트가 영상 편집 속도를 높이려고 만든 캐시입니다. 매우 커지기 쉽습니다.",
			"프로그램의 [환경 설정 → 미디어 캐시 → 삭제]를 쓰거나, 프로그램을 끈 뒤 폴더 내용을 지우세요."),
		R(`^~/appdata/(roaming|local)/jetbrains$|^~/library/caches/jetbrains$`, CAUTION, "JetBrains IDE 데이터",
			"IntelliJ, PyCharm 등의 설정·인덱스·캐시입니다.",
			"이전 버전 폴더(예: PyCharm2023.1)는 지워도 됩니다. 현재 버전 폴더는 IDE의 [File → Invalidate Caches]로 정리하세요.", "cand"),
		R(`^~/appdata/local/android/sdk$|^~/library/android/sdk$|^~/android/sdk$`, CAUTION, "Android SDK",
			"안드로이드 앱 개발 도구입니다.",
			"Android Studio → [SDK Manager]에서 안 쓰는 플랫폼·시스템 이미지를 제거하세요.", "cand"),
		R(`^~/\.android/avd$`, CAUTION, "안드로이드 에뮬레이터 이미지",
			"안드로이드 가상 기기 파일입니다. 기기 하나당 수 GB입니다.",
			"Android Studio → [Device Manager]에서 안 쓰는 가상 기기를 삭제하세요.", "cand"),
		R(`^~/\.gradle/(caches|wrapper/dists)$`, SAFE, "Gradle 캐시",
			"자바·안드로이드 빌드 도구가 받아 둔 라이브러리입니다.", "지워도 됩니다. 다음 빌드 때 다시 받습니다."),
		R(`^~/\.m2/repository$`, SAFE, "Maven 저장소 캐시",
			"자바 빌드 도구가 받아 둔 라이브러리입니다.", "지워도 됩니다. 다음 빌드 때 다시 받습니다."),
		R(`^~/\.nuget/packages$`, SAFE, "NuGet 패키지 캐시", ".NET 라이브러리 캐시입니다.", "'dotnet nuget locals all --clear' 로 정리하세요."),
		R(`^~/\.cargo/registry$`, SAFE, "Rust 패키지 캐시", "Rust 라이브러리 다운로드 캐시입니다.", "지워도 됩니다. 다음 빌드 때 다시 받습니다."),
		R(`^~/go/pkg/mod$`, SAFE, "Go 모듈 캐시", "Go 라이브러리 다운로드 캐시입니다.", "'go clean -modcache' 로 정리하세요."),
		R(`/(anaconda3|miniconda3|miniforge3|\.conda)/pkgs$`, SAFE, "conda 패키지 캐시",
			"Anaconda가 받아 둔 패키지 설치 파일입니다.", "'conda clean --all' 로 정리하세요."),
		R(`/(anaconda3|miniconda3|miniforge3|\.conda)/envs$`, CAUTION, "conda 가상환경",
			"프로젝트별로 만든 파이썬 환경입니다.",
			"'conda env list' 로 목록을 보고 안 쓰는 환경은 'conda env remove -n 이름' 으로 지우세요.", "cand"),
		R(`^~/(anaconda3|miniconda3|miniforge3)$`, CAUTION, "Anaconda 파이썬",
			"Anaconda/Miniconda 파이썬 설치본입니다.", "쓰고 있다면 그대로 두세요. 안 쓴다면 [설정 → 앱]에서 제거하세요.", "nocand"),
		R(`^~/\.cache/huggingface$`, CAUTION, "Hugging Face AI 모델 캐시",
			"내려받은 AI 모델 파일입니다. 모델 하나가 수 GB일 수 있습니다.",
			"안 쓰는 모델은 지워도 됩니다(다시 쓰려면 다시 받아야 함). 'huggingface-cli delete-cache' 로 골라 지울 수 있습니다.", "cand"),
		R(`^~/\.ollama/models$`, CAUTION, "Ollama 로컬 AI 모델",
			"내려받은 로컬 언어 모델입니다.", "'ollama list' 로 확인하고 'ollama rm 모델이름' 으로 지우세요.", "cand"),
		R(`^~/\.cache$`, SAFE, "사용자 캐시 폴더 (~/.cache)", cacheDesc, cacheAdv),
		R(`^~/\.vscode/extensions$`, CAUTION, "VS Code 확장 프로그램",
			"VS Code에 설치한 확장 프로그램입니다.", "VS Code의 확장 탭에서 안 쓰는 확장을 제거하세요.", "nocand"),
		R(`^~/appdata/roaming/code/user/workspacestorage$|^~/library/application support/code/user/workspacestorage$|^~/\.config/code/user/workspacestorage$`,
			SAFE, "VS Code 작업 공간 캐시", "VS Code가 열어 봤던 폴더별로 저장한 상태 정보입니다.", "VS Code를 끄고 지워도 됩니다."),
		R(`^~/appdata/(local|roaming|locallow)$`, CAUTION, "앱 데이터 (숨김 폴더)",
			"프로그램 설정, 캐시, 로그인 정보가 저장되는 숨김 폴더입니다.",
			"통째로 지우면 프로그램 설정이 모두 날아갑니다. 하위의 캐시·임시 폴더만 정리하세요.", "nocand"),
		R(`^~/appdata$`, CAUTION, "앱 데이터 (숨김 폴더)",
			"프로그램 설정, 캐시, 로그인 정보가 저장되는 숨김 폴더입니다.",
			"통째로 지우면 프로그램 설정이 모두 날아갑니다. 하위의 캐시·임시 폴더만 정리하세요.", "nocand"),

		// ===================== 게임 =====================
		R(`/steamapps/common$`, CAUTION, "Steam 설치 게임",
			"Steam으로 설치한 게임 파일입니다. 게임 하나가 수십 GB인 경우가 많습니다.",
			"폴더를 직접 지우지 말고 Steam 라이브러리 → 게임 오른쪽 클릭 → [관리 → 제거]를 쓰세요.", "cand"),
		R(`/steamapps/shadercache$`, SAFE, "Steam 셰이더 캐시",
			"게임 그래픽을 빨리 띄우려고 만든 캐시입니다.", "지워도 됩니다(게임 첫 실행 시 다시 만들어짐)."),
		R(`/steamapps/(downloading|temp)$`, CAUTION, "Steam 다운로드 중 파일",
			"내려받는 중이던 게임 파일입니다.", "진행 중인 다운로드가 없다면 지워도 됩니다.", "cand"),
		R(`/steamapps/workshop$`, CAUTION, "Steam 창작마당 콘텐츠",
			"구독한 모드·맵 등입니다.", "Steam에서 구독을 해제하면 지워집니다.", "cand"),
		R(`/steamlibrary$`, CAUTION, "Steam 게임 라이브러리 폴더",
			"Steam 게임을 설치하도록 지정한 폴더입니다.", "하위 steamapps/common 의 게임을 Steam에서 제거하세요.", "nocand"),
		R(`/steamapps$`, CAUTION, "Steam 라이브러리",
			"Steam 게임과 관련 데이터가 있는 곳입니다.", "하위 'common' 폴더의 게임을 Steam에서 제거하세요.", "nocand"),
		R(`/epic games$`, CAUTION, "Epic Games 게임",
			"Epic Games 런처로 설치한 게임입니다.", "Epic Games 런처 → 라이브러리 → 게임 메뉴 → [제거].", "cand"),
		R(`/riot games$`, CAUTION, "Riot 게임 (리그 오브 레전드, 발로란트 등)",
			"Riot 클라이언트로 설치한 게임입니다.", "[설정 → 앱 → 설치된 앱]에서 해당 게임을 제거하세요.", "cand"),

		// ===================== 개발 폴더 (이름으로 판단) =====================
		R(`/node_modules$`, SAFE, "Node.js 패키지 (node_modules)",
			"자바스크립트 프로젝트가 쓰는 라이브러리 폴더입니다. 프로젝트마다 수백 MB씩 생깁니다.",
			"지워도 프로젝트 폴더에서 'npm install' 을 하면 다시 생깁니다. 안 쓰는 프로젝트라면 지워도 됩니다.", "generic"),
		R(`/(__pycache__|\.pytest_cache|\.mypy_cache|\.ruff_cache|\.ipynb_checkpoints|\.tox)$`, SAFE, "파이썬 캐시",
			"파이썬이 실행 속도를 위해 만든 캐시입니다.", "지워도 자동으로 다시 만들어집니다.", "generic"),
		R(`/(\.venv|venv)$`, CAUTION, "파이썬 가상환경",
			"프로젝트 전용으로 설치한 파이썬 패키지 폴더입니다.",
			"requirements.txt 같은 목록이 있으면 다시 만들 수 있습니다. 안 쓰는 프로젝트라면 지워도 됩니다.", "cand", "generic"),
		R(`/(\.next|\.nuxt|\.turbo|\.parcel-cache|\.angular|\.svelte-kit|\.expo|\.dart_tool)$`, SAFE, "웹/앱 빌드 캐시",
			"개발 도구가 빌드 속도를 위해 만든 캐시입니다.", "지워도 다음 빌드 때 다시 만들어집니다.", "generic"),
		R(`/\.git$`, KEEP, "Git 저장소 기록",
			"프로젝트의 버전 관리 기록(커밋 이력)입니다.",
			"이 폴더만 지우면 이력이 모두 사라집니다. 프로젝트 자체가 필요 없다면 프로젝트 폴더 전체를 지우세요.", "generic"),

		// ===================== macOS =====================
		R(`^~/library/caches$`, SAFE, "앱 캐시 (macOS)", cacheDesc, cacheAdv),
		R(`^~/library/logs$`, SAFE, "앱 로그 (macOS)", "앱이 남긴 동작 기록입니다.", "지워도 됩니다."),
		R(`^~/library/developer/xcode/deriveddata$`, SAFE, "Xcode 빌드 캐시",
			"Xcode 빌드 중간 결과물입니다. 수십 GB까지 커질 수 있습니다.", "Xcode를 끄고 지워도 됩니다."),
		R(`^~/library/developer/xcode/(ios|watchos|tvos|visionos) devicesupport$`, SAFE, "Xcode 기기 지원 파일",
			"연결했던 기기의 OS 버전별 디버깅 파일입니다.", "오래된 OS 버전 폴더는 지워도 됩니다."),
		R(`^~/library/developer/xcode/archives$`, CAUTION, "Xcode 아카이브",
			"배포용으로 만든 앱 빌드 기록입니다.", "이미 배포한 오래된 버전은 지워도 됩니다.", "cand"),
		R(`^~/library/developer/coresimulator$`, CAUTION, "iOS 시뮬레이터",
			"iOS 시뮬레이터 기기 데이터입니다.", "터미널에서 'xcrun simctl delete unavailable' 로 정리하세요.", "cand"),
		R(`^~/library/(containers|group containers)$`, CAUTION, "앱 샌드박스 데이터",
			"App Store 앱의 데이터 보관소입니다.", "통째로 지우지 마세요. 앱 안의 설정에서 데이터를 정리하세요.", "nocand"),
		R(`^~/library/mail$`, CAUTION, "메일 데이터",
			"메일 앱이 받아 둔 메일과 첨부 파일입니다.", "메일 앱에서 큰 첨부 파일이 있는 메일을 지우세요.", "nocand"),
		R(`^~/library/messages$`, CAUTION, "메시지(iMessage) 첨부 파일",
			"메시지로 주고받은 사진·동영상입니다.", "[시스템 설정 → 일반 → 저장 공간 → 메시지]에서 큰 첨부 파일을 정리하세요.", "cand"),
		R(`^~/library/[^/]+$`, CAUTION, "사용자 라이브러리 (숨김)",
			"앱 설정, 캐시, 데이터가 저장되는 곳입니다.", "통째로 지우지 마세요. 하위의 캐시 폴더만 정리하세요.", "nocand"),
		R(`^~/library$`, CAUTION, "사용자 라이브러리 (숨김)",
			"앱 설정, 캐시, 데이터가 저장되는 곳입니다.", "통째로 지우지 마세요. 하위의 캐시 폴더만 정리하세요.", "nocand"),
		R(`^~/\.trash$`, SAFE, "휴지통", "지운 파일이 보관되어 있는 곳입니다.", "Finder → 휴지통 비우기."),
		R(`\.photoslibrary$`, KEEP, "사진 보관함",
			"사진 앱의 보관함 패키지입니다.",
			"Finder에서 내부를 건드리면 보관함이 망가집니다. 사진은 사진 앱에서 지우고 '최근 삭제된 항목'도 비우세요."),
		R(`^/system$`, KEEP, "macOS 시스템", "macOS 운영체제 파일입니다.", "지우지 마세요."),
		R(`^/library/caches$`, SAFE, "시스템 공용 캐시", cacheDesc, cacheAdv),
		R(`^/library$`, CAUTION, "공용 라이브러리", "모든 사용자가 쓰는 앱 설정·드라이버·글꼴 등입니다.", "통째로 지우지 마세요.", "nocand"),
		R(`^/applications$`, CAUTION, "응용 프로그램",
			"설치된 앱(.app)이 있는 곳입니다.",
			"안 쓰는 앱은 .app 을 휴지통으로 옮겨서 지울 수 있습니다. 앱 안쪽(패키지 내용)은 건드리지 마세요.", "nocand"),
		R(`^/private/var/vm$`, KEEP, "가상 메모리(스왑) · 잠자기 이미지",
			"시스템이 메모리를 보조하려고 쓰는 파일입니다.", "지우지 마세요. 재부팅하면 줄어듭니다."),
		R(`^/private/var/folders$`, CAUTION, "시스템 임시·캐시 폴더",
			"macOS가 관리하는 임시 파일입니다.", "직접 지우지 마세요. 재부팅하면 일부 정리됩니다.", "nocand"),
		R(`^/(tmp|var/tmp|private/tmp|private/var/tmp)$`, SAFE, "시스템 임시 폴더",
			"프로그램이 잠깐 쓰는 임시 파일입니다.", "재부팅하면 대부분 정리됩니다."),
		R(`^/cores$`, SAFE, "충돌 코어 덤프", "프로그램 충돌 시 남은 메모리 기록입니다.", "지워도 됩니다."),
		R(`^/opt/homebrew$|^/usr/local/homebrew$|^/usr/local/cellar$`, CAUTION, "Homebrew 패키지",
			"Homebrew로 설치한 프로그램입니다.", "'brew cleanup' 으로 이전 버전을 정리하세요.", "cand"),
		R(`^/opt$`, CAUTION, "추가 설치 프로그램 (/opt)", "따로 설치한 프로그램이 있는 곳입니다.", "프로그램 제거 기능으로 지우세요.", "nocand"),
		R(`^/private$`, KEEP, "시스템 데이터", "macOS 시스템 데이터입니다.", "지우지 마세요."),

		// ===================== Linux =====================
		R(`^/var/cache/apt$`, SAFE, "apt 패키지 캐시", "설치 후 남은 패키지 파일입니다.", "'sudo apt clean' 을 실행하세요."),
		R(`^/var/log$`, CAUTION, "시스템 로그", "시스템 동작 기록입니다.", "'sudo journalctl --vacuum-size=200M' 으로 줄이세요.", "cand"),
		R(`^/var/lib/docker$`, CAUTION, "Docker 데이터", "Docker 이미지와 컨테이너입니다.", "'docker system prune -a' 로 정리하세요.", "cand"),
		R(`^/var/lib/snapd$`, CAUTION, "snap 패키지 데이터", "snap 앱과 이전 버전입니다.",
			"'snap list --all' 에서 disabled 상태인 이전 리비전을 'sudo snap remove 이름 --revision=번호' 로 지우세요.", "cand"),
		R(`^/var$`, CAUTION, "시스템 가변 데이터", "로그, 캐시, 데이터베이스 등입니다.", "통째로 지우지 마세요.", "nocand"),
		R(`^/snap$`, KEEP, "snap 앱", "snap으로 설치한 앱입니다.", "'sudo snap remove 이름' 으로 제거하세요."),
		R(`^~/\.local/share/trash$`, SAFE, "휴지통", "지운 파일이 보관되어 있는 곳입니다.", "파일 관리자에서 휴지통 비우기."),
		R(`^/(usr|bin|sbin|etc|boot|lib|lib32|lib64|libx32)$`, KEEP, "운영체제 파일", "운영체제와 기본 프로그램 파일입니다.", "지우지 마세요."),

		// ===================== 이름으로 판단하는 일반 규칙 =====================
		R(`/(cache|caches|\.cache|cache2|_cacache|code cache|gpucache|cache_data|cachestorage|cachedata|shadercache|grshadercache|graphitedawncache|dawncache|dawnwebgpucache|dawngraphitecache|media cache|crashpad|crash reports|crashdumps|blob_storage|service worker)$`,
			SAFE, "캐시", cacheDesc, cacheAdv, "generic"),
		R(`/(temp|tmp)$`, CAUTION, "임시 폴더",
			"임시 파일을 담는 폴더로 보입니다.",
			"프로그램을 모두 종료한 뒤 내용을 지워도 대부분 괜찮습니다. 이름만 temp인 개인 폴더일 수도 있으니 먼저 확인하세요.", "cand", "generic"),
		R(`/logs$`, CAUTION, "로그 폴더",
			"프로그램 동작 기록(로그)을 담는 폴더로 보입니다.", "크다면 프로그램을 끈 뒤 지워도 대부분 문제없습니다.", "cand", "generic"),
	}
}

// ---------------------------------------------------------------------------
// 판단기
// ---------------------------------------------------------------------------

type Result struct {
	Level   int
	Kind    string
	Desc    string
	Advice  string
	Source  string // rule | inherit | guess | file
	Cand    bool
	Inherit bool
	Origin  *Node
	Rule    *Rule  // 판단에 쓰인 규칙 (물려받은 경우 원래 규칙)
	NoDel   bool   // 파일 단위로 삭제를 막음
	Why     string // 막은 이유
}

type Classifier struct {
	mu    sync.Mutex
	cache map[*Node]*Result
	paths map[*Node]string
}

func NewClassifier() *Classifier {
	return &Classifier{cache: map[*Node]*Result{}, paths: map[*Node]string{}}
}

func (c *Classifier) Path(n *Node) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.path(n)
}

func (c *Classifier) path(n *Node) string {
	if p, ok := c.paths[n]; ok {
		return p
	}
	var p string
	if n.Parent == nil {
		p = n.Name
	} else {
		p = filepath.Join(c.path(n.Parent), n.Name)
	}
	c.paths[n] = p
	return p
}

func (c *Classifier) Classify(n *Node) *Result {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.classify(n)
}

func (c *Classifier) classify(n *Node) *Result {
	if r, ok := c.cache[n]; ok {
		return r
	}
	var parent *Result
	if n.Parent != nil {
		parent = c.classify(n.Parent)
	}
	underKeep := parent != nil && parent.Level == KEEP
	p := norm(c.path(n))
	var res *Result
	for _, r := range rules {
		if r.Generic && underKeep {
			continue
		}
		if r.rx.MatchString(p) {
			res = &Result{Level: r.Level, Kind: r.Kind, Desc: r.Desc, Advice: r.Advice, Source: "rule", Cand: r.Cand, Inherit: r.Inherit, Origin: n, Rule: r}
			break
		}
	}
	if res == nil {
		if parent != nil && parent.Inherit {
			res = &Result{Level: parent.Level, Kind: parent.Kind, Desc: parent.Desc, Advice: parent.Advice, Source: "inherit", Inherit: true, Origin: parent.Origin, Rule: parent.Rule}
		} else {
			res = guess(n)
		}
	}
	c.cache[n] = res
	return res
}

func guess(n *Node) *Result {
	var total int64
	for _, v := range n.Comp {
		total += v
	}
	g := func(lv int, kind, desc, adv string) *Result {
		return &Result{Level: lv, Kind: kind, Desc: desc, Advice: adv, Source: "guess", Origin: n}
	}
	if total == 0 {
		if n.NFiles == 0 {
			return g(UNKNOWN, "빈 폴더", "파일이 없는 폴더입니다.", "용량을 거의 차지하지 않으니 그대로 둬도 됩니다.")
		}
		return g(UNKNOWN, "작은 파일 모음", "용량이 거의 없는 파일만 있습니다.", "정리해도 공간 이득이 거의 없습니다.")
	}
	t := float64(total)
	media := float64(n.Comp[0]+n.Comp[1]+n.Comp[2]+n.Comp[3]) / t
	prog := float64(n.Comp[5]) / t
	arch := float64(n.Comp[4]) / t
	dev := float64(n.Comp[6]) / t
	switch {
	case media >= 0.6:
		return g(PERSONAL, "개인 파일로 보임 (사진·영상·문서 위주)",
			"알려진 시스템 폴더가 아니고, 내용 대부분이 사진·영상·음악·문서입니다.",
			"직접 만든 파일이나 받은 파일일 가능성이 큽니다. 필요한지 직접 확인하고, 지우기 전에 백업을 권장합니다.")
	case prog >= 0.4:
		return g(CAUTION, "프로그램·게임 파일로 보임",
			"실행 파일(.exe/.dll)이나 게임 데이터가 대부분입니다.",
			"설치된 프로그램이라면 폴더를 직접 지우지 말고 [설정 → 앱]이나 해당 런처에서 제거하세요.")
	case arch >= 0.5:
		return g(CAUTION, "압축·설치 파일 위주",
			"압축 파일(.zip 등)이나 설치 파일(.msi/.iso 등)이 대부분입니다.",
			"이미 설치했거나 압축을 풀었다면 지워도 되는 경우가 많습니다. 내용을 확인하세요.")
	case dev >= 0.5:
		return g(UNKNOWN, "개발 프로젝트로 보임",
			"소스 코드와 개발 관련 파일이 대부분입니다.",
			"내 프로젝트라면 직접 판단하세요. 안의 node_modules, .venv 같은 폴더는 지워도 다시 만들 수 있습니다.")
	}
	return g(UNKNOWN, "알 수 없음",
		"알려진 폴더가 아니고, 파일 구성으로도 판단하기 어렵습니다.",
		"'파일 구성'과 폴더 이름을 보고 판단하세요. 무엇인지 모르는 폴더는 지우지 않는 것이 안전합니다. 폴더 이름으로 인터넷 검색을 해 보는 것도 방법입니다.")
}

var (
	vdiskExt     = setOf("vhdx vhd vmdk vdi qcow2 avhdx")
	installerExt = setOf("exe msi msix pkg dmg iso img appimage deb rpm")
	archiveExt   = setOf("zip rar 7z tar gz tgz bz2 xz zst alz egg")
)

func setOf(s string) map[string]bool {
	m := map[string]bool{}
	for _, f := range strings.Fields(s) {
		m[f] = true
	}
	return m
}

func (c *Classifier) ClassifyFile(name string, n *Node) *Result {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.classifyFile(name, n)
}

func (c *Classifier) classifyFile(name string, n *Node) *Result {
	low := strings.ToLower(name)
	ext := extOf(name)
	f := func(lv int, kind, desc, adv string, cand bool) *Result {
		return &Result{Level: lv, Kind: kind, Desc: desc, Advice: adv, Source: "file", Cand: cand}
	}
	switch {
	case low == "pagefile.sys" || low == "swapfile.sys":
		return f(KEEP, "가상 메모리 파일", "메모리가 부족할 때 Windows가 쓰는 파일입니다.",
			"직접 지우지 마세요. 크기를 바꾸려면 [설정 → 시스템 → 정보 → 고급 시스템 설정 → 성능 설정 → 고급 → 가상 메모리]에서 조정하세요.", false)
	case low == "hiberfil.sys":
		r := f(CAUTION, "최대 절전 모드 파일", "최대 절전 모드와 빠른 시작에 쓰이는 파일로, 메모리 크기만큼 차지합니다.",
			"최대 절전 모드를 안 쓴다면 관리자 명령 프롬프트에서 'powercfg /h off' 로 없앨 수 있습니다(빠른 시작도 꺼집니다). 직접 지우지는 마세요.", true)
		r.NoDel, r.Why = true, "이 파일은 직접 지울 수 없습니다. 위 안내대로 powercfg 명령을 사용하세요."
		return r
	case low == "sleepimage":
		return f(KEEP, "잠자기 이미지", "Mac이 잠자기 상태에 들어갈 때 쓰는 파일입니다.", "지우지 마세요.", false)
	case low == "memory.dmp" || ext == "dmp":
		return f(SAFE, "오류 덤프 파일", "프로그램이나 시스템 오류 때 남은 진단 파일입니다.", "오류를 분석할 계획이 없다면 지워도 됩니다.", true)
	case vdiskExt[ext]:
		r := f(CAUTION, "가상 디스크 (WSL·Docker·가상 머신)",
			"가상 머신이나 WSL, Docker가 쓰는 디스크 파일입니다. 안에 운영체제와 파일 전체가 들어 있습니다.",
			"직접 지우면 그 안의 데이터가 모두 사라집니다. 해당 프로그램 안에서 정리하세요.", false)
		r.NoDel, r.Why = true, "가상 디스크는 이 앱에서 지울 수 없게 막아 두었습니다. 해당 프로그램 안에서 정리하세요."
		return r
	}
	parent := c.classify(n)
	if parent.Level == PERSONAL {
		if installerExt[ext] {
			return f(CAUTION, "설치 파일 / 디스크 이미지", "프로그램 설치 파일 또는 디스크 이미지입니다.",
				"이미 설치를 마쳤다면 지워도 됩니다(필요하면 다시 받으면 됨).", true)
		}
		if archiveExt[ext] {
			return f(CAUTION, "압축 파일", "여러 파일을 묶은 압축 파일입니다.", "이미 압축을 풀어서 쓰고 있다면 지워도 됩니다.", true)
		}
	}
	if ext == "tmp" || ext == "temp" {
		return f(SAFE, "임시 파일", "프로그램이 잠깐 쓰려고 만든 파일입니다.", "해당 프로그램이 꺼져 있다면 지워도 됩니다.", true)
	}
	if ext == "log" {
		return f(CAUTION, "로그 파일", "프로그램 동작 기록입니다.", "큰 로그 파일은 프로그램을 끈 뒤 지워도 대부분 괜찮습니다.", true)
	}
	return &Result{Level: parent.Level, Kind: parent.Kind, Desc: parent.Desc, Advice: parent.Advice, Source: "inherit", Origin: parent.Origin, Rule: parent.Rule}
}

type Cand struct {
	N *Node
	R *Result
}

// Candidates: 알려진 정리 대상 (가장 바깥쪽 하나만 → 중복 계산 없음).
// 안쪽에 판단이 다른 폴더가 있으면(예: ~/.cache 안의 AI 모델) 하위 폴더 단위로 나눔.
func (c *Classifier) Candidates(root *Node, minSize int64) []Cand {
	c.mu.Lock()
	defer c.mu.Unlock()
	hasOverride := func(n *Node) bool {
		lv := c.classify(n).Level
		st := append([]*Node(nil), n.Children...)
		for len(st) > 0 {
			x := st[len(st)-1]
			st = st[:len(st)-1]
			if x.Size < minSize {
				continue
			}
			xr := c.classify(x)
			if xr.Source == "rule" && xr.Level != lv {
				return true
			}
			st = append(st, x.Children...)
		}
		return false
	}
	type item struct {
		n      *Node
		forced bool
	}
	var out []Cand
	stack := []item{{root, false}}
	for len(stack) > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := it.n
		if n.Size < minSize {
			continue
		}
		r := c.classify(n)
		if n != root && ((r.Source == "rule" && r.Cand) || it.forced) {
			if it.forced && (r.Level == KEEP || r.Level == UNKNOWN) {
				continue
			}
			if !hasOverride(n) {
				out = append(out, Cand{n, r})
				continue
			}
			for _, ch := range n.Children {
				stack = append(stack, item{ch, true})
			}
			continue
		}
		for _, ch := range n.Children {
			stack = append(stack, item{ch, false})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].N.Size > out[j].N.Size })
	return out
}

// Hotspots: 용량이 실제로 몰려 있는 폴더 (큰 하위 폴더 하나가 절반 이상인 상위 폴더는 제외)
func Hotspots(root *Node, limit int) []*Node {
	thr := 50 * MB
	if t := root.Size / 500; t > thr {
		thr = t
	}
	var out []*Node
	stack := []*Node{root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		dominant := false
		for _, ch := range n.Children {
			if ch.Size >= thr {
				stack = append(stack, ch)
				if ch.Size*2 >= n.Size {
					dominant = true
				}
			}
		}
		if n != root && n.Size >= thr && !dominant {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// ---------------------------------------------------------------------------
// 삭제(휴지통) 정책
// ---------------------------------------------------------------------------

// 판단 종류별 삭제 방법. 여기 없으면 '폴더째 휴지통' (단, '삭제 금지'는 항상 막음)
//
//	empty     : 폴더는 두고 안의 내용만 휴지통으로 (임시·캐시 폴더)
//	nodel     : 이 폴더 자체는 막음 (안의 항목은 골라서 지울 수 있음)
//	nodeltree : 이 폴더와 그 안의 항목 모두 막음
var delPolicyByKind = map[string]string{
	"Windows 임시 파일": "empty", "Windows 업데이트 다운로드 파일": "empty", "Windows 업데이트 작업 폴더": "nodeltree",
	"시스템 오류 덤프": "empty", "Windows 로그": "nodeltree", "프리페치": "nodeltree",
	"이전 Windows 설치본": "nodeltree", "Windows 업그레이드 임시 파일": "nodeltree", "휴지통": "nodeltree",
	"설치 패키지 캐시": "nodeltree", "Windows 오류 보고서": "empty", "NVIDIA 드라이버 다운로드 파일": "empty",
	"프로그램 공용 데이터 (숨김)": "nodeltree", "사용자 폴더 모음": "nodel", "공용/기본 사용자 폴더": "nodeltree",
	"다른 사용자 계정": "nodeltree", "내 사용자 폴더": "nodel", "카카오톡 받은 파일": "empty",
	"다운로드": "nodel", "바탕 화면": "nodel", "문서": "nodel", "사진": "nodel", "동영상": "nodel", "음악": "nodel",
	"OneDrive (클라우드 동기화)": "nodel", "클라우드 드라이브 (Dropbox, Google Drive 등)": "nodel", "iCloud Drive": "nodel",
	"사용자 임시 파일 (%TEMP%)": "empty", "인터넷 임시 파일": "empty", "미리 보기(썸네일) 캐시": "empty",
	"오류 보고서": "empty", "프로그램 충돌 덤프": "empty", "그래픽 셰이더 캐시": "empty",
	"WSL 리눅스 가상 디스크": "nodeltree", "Microsoft Store 앱 데이터": "nodeltree", "Docker 데이터": "nodeltree",
	"브라우저 사용자 데이터": "nodeltree", "파이어폭스 프로필": "nodeltree", "카카오톡 데이터": "nodeltree",
	"Adobe 미디어 캐시": "empty", "Anaconda 파이썬": "nodel", "사용자 캐시 폴더 (~/.cache)": "empty",
	"VS Code 확장 프로그램": "nodel", "VS Code 작업 공간 캐시": "empty", "앱 데이터 (숨김 폴더)": "nodel",
	"Steam 설치 게임": "nodel", "Steam 셰이더 캐시": "empty", "Steam 다운로드 중 파일": "empty",
	"Steam 창작마당 콘텐츠": "nodel", "Steam 게임 라이브러리 폴더": "nodel", "Steam 라이브러리": "nodel",
	"Epic Games 게임": "nodel", "Riot 게임 (리그 오브 레전드, 발로란트 등)": "nodeltree",
	"앱 캐시 (macOS)": "empty", "앱 로그 (macOS)": "empty", "Xcode 빌드 캐시": "empty", "Xcode 기기 지원 파일": "empty",
	"iOS 시뮬레이터": "nodeltree", "앱 샌드박스 데이터": "nodeltree", "메일 데이터": "nodeltree",
	"메시지(iMessage) 첨부 파일": "nodeltree", "사용자 라이브러리 (숨김)": "nodel", "시스템 공용 캐시": "empty",
	"공용 라이브러리": "nodeltree", "응용 프로그램": "nodel", "시스템 임시·캐시 폴더": "nodeltree",
	"시스템 임시 폴더": "empty", "충돌 코어 덤프": "empty", "Homebrew 패키지": "nodeltree",
	"추가 설치 프로그램 (/opt)": "nodeltree", "apt 패키지 캐시": "nodeltree", "시스템 로그": "nodeltree",
	"snap 패키지 데이터": "nodeltree", "시스템 가변 데이터": "nodeltree",
	"캐시": "empty", "임시 폴더": "empty", "로그 폴더": "empty",
}

var delWhyByKind = map[string]string{
	"이전 Windows 설치본":      "권한 문제로 이 앱이나 탐색기로는 지울 수 없습니다. 위 안내대로 [디스크 정리]를 사용하세요.",
	"Windows 업그레이드 임시 파일": "권한 문제로 이 앱이나 탐색기로는 지울 수 없습니다. 위 안내대로 [디스크 정리]를 사용하세요.",
	"휴지통":                 "휴지통은 [휴지통 비우기]로 비우세요.",
	"다른 사용자 계정":           "다른 사용자의 파일은 이 앱에서 지울 수 없게 막아 두었습니다.",
	"다운로드":                "다운로드 폴더 자체는 지울 수 없습니다. 펼쳐서 안의 파일이나 폴더를 골라 지우세요.",
	"WSL 리눅스 가상 디스크":      "지우면 리눅스 안의 파일이 모두 사라집니다. 위 안내대로 wsl 명령을 사용하세요.",
	"Steam 설치 게임":         "게임 폴더 전체는 한 번에 지울 수 없습니다. Steam에서 게임을 제거하는 것을 권장합니다.",
	"Riot 게임 (리그 오브 레전드, 발로란트 등)": "보안 프로그램(Vanguard)이 함께 설치되어 있어 직접 지우면 안 됩니다. [설정 → 앱]에서 제거하세요.",
	"카카오톡 데이터":                    "지우면 PC 카카오톡 대화가 사라질 수 있습니다. 카카오톡 설정의 '캐시 데이터 삭제'를 쓰세요.",
	"브라우저 사용자 데이터":                "지우면 북마크·비밀번호가 사라질 수 있습니다. 브라우저 설정에서 캐시만 지우세요. (안쪽의 Cache 폴더는 이 앱에서 비울 수 있습니다.)",
}

func applyDelPolicy(rs []*Rule) []*Rule {
	for _, r := range rs {
		switch delPolicyByKind[r.Kind] {
		case "empty":
			r.DelMode = "contents"
		case "nodel":
			r.DelMode = "none"
		case "nodeltree":
			r.DelMode = "none"
			r.NoDelTree = true
		}
		r.Why = delWhyByKind[r.Kind]
	}
	return rs
}

type Policy struct {
	Allowed bool   `json:"allowed"`
	Mode    string `json:"mode,omitempty"` // folder | contents | file
	Strong  bool   `json:"strong"`         // 한 번 더 확인 필요 (삭제 가능 이외)
	Reason  string `json:"reason,omitempty"`
	Note    string `json:"note,omitempty"` // 안에 함께 들어 있는 주의 항목
}

const (
	keepReason = "시스템이나 프로그램이 쓰는 곳이라 이 앱에서는 지울 수 없게 막아 두었습니다. 위의 안내 방법을 사용하세요."
	nodelWhy   = "이 폴더는 통째로 지우면 문제가 생길 수 있어 막아 두었습니다. 위의 안내대로 정리하거나, 펼쳐서 안의 항목을 골라 지우세요."
	treeWhy    = "이 폴더와 그 안의 항목은 직접 지우면 문제가 생길 수 있어 막아 두었습니다. 위의 안내대로 정리하세요."
)

// protectedPath: 드라이브 최상위, 내 홈 폴더, 홈 폴더를 품은 상위 폴더는 항상 막음
func protectedPath(p string) bool {
	n := norm(p)
	if n == "~" || n == "/" || (len(n) <= 3 && strings.HasSuffix(strings.TrimRight(n, "/"), ":")) {
		return true
	}
	return homeN != "" && strings.HasPrefix(homeN+"/", n+"/")
}

func blockedBy(r *Rule, tree bool) Policy {
	why := r.Why
	if why == "" {
		why = nodelWhy
		if tree {
			why = treeWhy
		}
	}
	return Policy{Reason: why}
}

func (c *Classifier) Policy(n *Node) Policy {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.policy(n)
}

func (c *Classifier) policy(n *Node) Policy {
	if n.Parent == nil {
		return Policy{Reason: "분석을 시작한 위치 자체는 여기서 지울 수 없습니다. 안의 항목을 골라 지우세요."}
	}
	if protectedPath(c.path(n)) {
		return Policy{Reason: "드라이브 최상위나 사용자 폴더는 지울 수 없게 막아 두었습니다."}
	}
	r := c.classify(n)
	if r.Level == KEEP {
		return Policy{Reason: keepReason}
	}
	if r.Rule != nil {
		if r.Source == "rule" && r.Rule.DelMode == "none" {
			return blockedBy(r.Rule, r.Rule.NoDelTree)
		}
		if r.Source == "inherit" && r.Rule.NoDelTree {
			return blockedBy(r.Rule, true)
		}
	}
	mode := "folder"
	if r.Source == "rule" && r.Rule != nil && r.Rule.DelMode == "contents" {
		mode = "contents"
	}
	pol := Policy{Allowed: true, Mode: mode, Strong: r.Level != SAFE}
	// 안쪽에 보호 대상이 있으면 막고, 주의 항목이 있으면 한 번 더 확인
	blockR, blockN, warn := c.inside(n)
	if blockR != nil {
		return Policy{Reason: fmt.Sprintf("안에 '%s'(%s)이(가) 들어 있어 통째로 지울 수 없게 막아 두었습니다. 펼쳐서 다른 항목을 골라 지우세요.",
			blockR.Kind, blockN.Name)}
	}
	if len(warn) > 0 {
		pol.Strong = true
		pol.Note = "안에 함께 들어 있는 항목: " + strings.Join(warn, ", ")
	}
	return pol
}

// inside: 하위 폴더 중 보호 대상(막힘)과 주의 항목 찾기 (1MB 이상만)
func (c *Classifier) inside(n *Node) (*Result, *Node, []string) {
	var warn []string
	seen := map[string]bool{}
	st := append([]*Node(nil), n.Children...)
	for len(st) > 0 {
		x := st[len(st)-1]
		st = st[:len(st)-1]
		if x.Size < MB {
			continue
		}
		r := c.classify(x)
		if r.Source == "rule" && r.Rule != nil {
			if (r.Level == KEEP && !r.Rule.Generic) || r.Rule.NoDelTree {
				return r, x, warn
			}
			if r.Level != SAFE && !seen[r.Kind] && len(warn) < 4 {
				seen[r.Kind] = true
				warn = append(warn, fmt.Sprintf("%s %s", r.Kind, humanSize(x.Size)))
			}
		}
		st = append(st, x.Children...)
	}
	return nil, nil, warn
}

func humanSize(n int64) string {
	f := float64(n)
	units := []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i < 2 || f >= 100 {
		return fmt.Sprintf("%.0f %s", f, units[i])
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

func (c *Classifier) FilePolicy(name string, n *Node) Policy {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.classifyFile(name, n)
	if r.Level == KEEP {
		return Policy{Reason: keepReason}
	}
	if r.NoDel {
		return Policy{Reason: r.Why}
	}
	if r.Source == "inherit" && r.Rule != nil && r.Rule.NoDelTree {
		return blockedBy(r.Rule, true)
	}
	return Policy{Allowed: true, Mode: "file", Strong: r.Level != SAFE}
}
