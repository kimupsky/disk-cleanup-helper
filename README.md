# 디스크 정리 도우미

내 컴퓨터와 휴대폰에서 **어떤 폴더가 용량을 가장 많이 차지하는지**, 그 폴더가 **무엇인지**, **지워도 되는지**를 알려 주는 정리 앱입니다.
지울 때는 바로 없애지 않고 휴지통으로 옮기기 때문에, 잘못 지웠다면 [정리 기록]에서 되돌릴 수 있습니다.

| | PC (Windows · macOS) | 모바일 (Android) |
|---|---|---|
| 버전 | 2.0.0 | 1.0.0 |
| 실행 | 설치 없이 실행 파일 하나 | APK 설치 |
| 만든 방식 | Go 백엔드 + 내장 웹 화면 | Kotlin 엔진 + WebView 화면 |
| 지운 파일 | 시스템 휴지통(Windows 휴지통 / macOS 휴지통) | 앱 전용 휴지통 |
| 인터넷 | 쓰지 않음 (내 컴퓨터 안에서만 동작) | 쓰지 않음 (인터넷 권한 없음) |

## 내려받기

[Releases](../../releases/latest)에서 받으세요.

| 파일 | 대상 |
|---|---|
| `DiskCleanupHelper-Windows.exe` | Windows 10 / 11 (64비트) |
| `DiskCleanupHelper-macOS.zip` | macOS 11 이상 (Apple 실리콘 · Intel 모두) |
| `DiskCleanupHelper-Android.apk` | Android 8.0 이상 |

**처음 실행할 때 경고가 나오는 이유:** 개인이 만든 앱이라 회사 코드 서명이 없어서 그렇습니다.

- Windows: "Windows의 PC 보호" 창에서 **추가 정보 → 실행**을 누릅니다.
- macOS: 압축을 풀고 앱을 `응용 프로그램` 폴더로 옮긴 뒤 터미널에서 아래 명령을 한 번 실행합니다.
  ```bash
  xattr -cr "/Applications/디스크 정리 도우미.app"
  ```
- Android: 설치할 때 **출처를 알 수 없는 앱 설치**를 허용해야 합니다. 첫 실행 후 **모든 파일 접근** 권한을 허용하면 분석이 시작됩니다.

---

## PC 버전

<img src="docs/screenshots/pc-tree.png" width="820" alt="PC 폴더 목록 화면">

### 주요 기능

- **폴더별 용량 분석** — 드라이브 전체를 빠르게 훑어 큰 폴더부터 보여 줍니다. 목록 보기와 사각형 지도 보기를 지원하고, 이름순 · 용량순 · 오래된 순 · 최신순으로 정렬할 수 있습니다.
- **지워도 되는지 판단** — 알려진 폴더(캐시, 임시 파일, 업데이트 잔여물, 개발 도구 캐시 등)는 규칙으로, 그 밖의 폴더는 안에 든 파일 종류로 판단해 5단계로 표시합니다.
  - `삭제 가능` · `확인 후 삭제` · `삭제 금지` · `개인 파일` · `미확인`
- **바로 정리** — 체크한 항목을 휴지통으로 옮깁니다. 시스템 폴더나 프로그램 폴더처럼 지우면 문제가 생기는 곳은 버튼이 막혀 있습니다.
- **정리 기록과 되돌리기** — 언제 무엇을 지웠는지 남기고, 휴지통에 남아 있는 동안 원래 자리로 되돌릴 수 있습니다.
- **중복 파일 찾기** — 크기 → 앞뒤 일부 → 전체 내용(SHA-256) 순서로 비교해 내용이 완전히 같은 파일만 묶습니다. 묶음마다 하나는 반드시 남깁니다.
- **오래된 파일** — 오랫동안 수정하지 않은 큰 파일을 모아 보여 줍니다.
- **지난 분석과 비교** — 이전 분석 결과와 비교해 어디가 늘고 줄었는지 보여 줍니다.
- **설치된 프로그램** — 크기 · 설치일 · 마지막 실행일을 보고 바로 제거 화면을 열 수 있습니다.
- **남은 찌꺼기** — 이미 지운 프로그램이 남겨 둔 설정 · 데이터 폴더를 찾습니다.
- **시스템 정리 도구 바로 열기** — 디스크 정리, 저장소 설정 등 운영체제 도구로 연결합니다.
- **설정** — 트레이 상주 켜기/끄기, 로그인 시 자동 실행, 다크 모드(시스템 따라가기 · 밝게 · 어둡게).

<p>
<img src="docs/screenshots/pc-duplicates.png" width="400" alt="중복 파일">
<img src="docs/screenshots/pc-history.png" width="400" alt="정리 기록">
</p>
<img src="docs/screenshots/pc-dark.png" width="820" alt="다크 모드">

---

## 모바일 버전 (Android)

<p>
<img src="docs/screenshots/mobile-home.png" width="200" alt="홈">
<img src="docs/screenshots/mobile-folders.png" width="200" alt="폴더">
<img src="docs/screenshots/mobile-clean.png" width="200" alt="정리 후보">
<img src="docs/screenshots/mobile-dark.png" width="200" alt="다크 모드">
</p>

아래쪽 탭 다섯 개로 나뉩니다.

| 탭 | 하는 일 |
|---|---|
| **홈** | 휴대폰 저장공간 사용량, 분석 시작, 바로 지울 수 있는 용량 요약, 용량이 몰린 폴더 |
| **폴더** | 폴더를 눌러 들어가며 용량 확인 (목록 / 사각형 지도, 정렬 선택) |
| **정리** | 정리 후보 · 큰 파일 · 오래된 파일 · 중복 파일 · 남은 찌꺼기 |
| **앱** | 설치된 앱의 크기 · 캐시 · 마지막 사용일, 앱 삭제와 앱 정보(캐시 삭제) 열기 |
| **더보기** | 정리 기록(되돌리기), 지난 분석과 비교, 앱 휴지통, 설정, 권한 |

휴대폰에 맞춘 판단 규칙이 들어 있습니다.

- **삭제 가능:** 사진 미리보기 캐시(`.thumbnails`) 등
- **개인 파일 (직접 확인 후 정리):** 카카오톡 · 텔레그램 · WhatsApp에서 받은 파일, 다운로드, 스크린샷, 화면 녹화
- **남은 찌꺼기:** `Android/media` 아래에 남은, 이미 지운 앱의 폴더
- **보호:** `DCIM/Camera` 같은 원본 사진 폴더는 폴더째 지울 수 없고, `Android/data` · `Android/obb`는 건드리지 않습니다.

<p>
<img src="docs/screenshots/mobile-duplicates.png" width="200" alt="중복 파일">
<img src="docs/screenshots/mobile-apps.png" width="200" alt="앱">
</p>

### 필요한 권한

| 권한 | 용도 | 필수 |
|---|---|---|
| 모든 파일 접근 | 폴더 분석, 지운 파일을 앱 휴지통으로 옮기기 | 예 |
| 사용 정보 접근 | 앱별 크기 · 캐시 · 마지막 사용일 보기 | 아니요 |
| 앱 목록 보기 · 앱 삭제 요청 | 앱 탭, 남은 찌꺼기 찾기, 앱 삭제 화면 열기 | 자동 |

### Android에서 알아 둘 점

- 지운 파일은 `내장 저장공간/.DiskCleanupHelper/trash`에 보관됩니다. **앱 휴지통을 비워야 실제 공간이 생깁니다.** 설정에서 7일 · 30일 뒤 자동 비우기를 고를 수 있습니다.
- Android 정책상 다른 앱의 캐시는 이 앱이 직접 지울 수 없습니다. 대신 해당 앱의 [앱 정보] 화면을 열어 드립니다.
- Android 11부터는 `Android/data` · `Android/obb` 안을 다른 앱이 볼 수 없어, 이 두 폴더의 크기는 실제보다 작게 나올 수 있습니다.
- '모든 파일 접근' 권한을 쓰는 앱은 Google Play 등록 심사가 까다로워, 지금은 APK로 직접 배포합니다.

---

## 안전하게 지우기 위한 설계

1. **바로 지우지 않습니다.** 항상 휴지통(PC는 시스템 휴지통, 모바일은 앱 휴지통)으로 옮기고 기록을 남깁니다.
2. **위험한 곳은 막혀 있습니다.** 운영체제 · 프로그램 폴더, 앱 데이터 폴더, 사용자 폴더 자체 등은 삭제 버튼이 비활성화됩니다. 막힌 폴더를 품은 상위 폴더도 함께 막힙니다.
3. **폴더째가 아니라 내용만 비우는 곳이 있습니다.** 캐시 · 임시 폴더처럼 폴더 자체는 있어야 하는 곳은 안의 내용만 비웁니다.
4. **판단이 애매하면 한 번 더 묻습니다.** '확인 후 삭제' · '개인 파일'은 "직접 확인했다"는 체크를 해야 지울 수 있습니다.
5. **중복 파일은 내용까지 비교합니다.** 이름이나 크기만 같은 파일은 중복으로 보지 않고, 묶음마다 하나는 반드시 남깁니다.
6. **밖으로 보내지 않습니다.** 분석 결과와 기록은 내 기기 안에만 저장됩니다.

---

## 직접 빌드하기

### PC

Go 1.23 이상과 python3, zip이 필요합니다. Linux · macOS · Windows(WSL) 어디서든 두 운영체제용을 한 번에 만듭니다.

```bash
cd pc
./scripts/build.sh          # dist/ 에 Windows exe 와 macOS 앱(zip) 생성
go test ./...               # 판단 규칙 · 삭제 정책 · 휴지통 정보 해석 시험
```

개발 중에는 `go run .` 으로 바로 실행할 수 있습니다.

### Android

JDK 17과 Android SDK(API 35)가 필요합니다.

```bash
cd mobile/android
./gradlew :engine:test             # 엔진 시험 (판단 규칙, 삭제·되돌리기, 중복 찾기)
./gradlew :app:assembleDebug       # app/build/outputs/apk/debug/app-debug.apk
```

배포용 서명 APK를 만들려면 `mobile/android/keystore.properties`를 만들고(저장소에는 올리지 않습니다) `./gradlew :app:assembleRelease`를 실행합니다.

```properties
storeFile=/절대경로/release.jks
storePassword=...
keyAlias=...
keyPassword=...
```

화면은 휴대폰 없이 PC 브라우저에서도 확인할 수 있습니다. 아무 폴더나 휴대폰 저장공간처럼 분석합니다.

```bash
./gradlew :devserver:installDist
devserver/build/install/devserver/bin/devserver <분석할 폴더> 47900 [앱목록.json]
# 브라우저에서 http://127.0.0.1:47900 을 휴대폰 크기로 열기
```

---

## 폴더 구조

```
pc/                         PC 버전 (Go)
  main.go api.go            시작, 창 띄우기, 화면과 주고받는 API
  scan.go rules.go          병렬 분석, 폴더 판단 규칙
  delete.go trash_*.go      삭제 정책, 휴지통으로 옮기기 · 되돌리기
  features.go               중복 · 오래된 파일 · 비교 · 남은 찌꺼기
  programs_*.go tools_*.go  설치된 프로그램, 시스템 도구
  tray_*.go store.go        트레이, 설정 · 기록 저장
  web/                      화면 (HTML · CSS · JS, 실행 파일 안에 포함)
  scripts/                  빌드 스크립트
mobile/android/             모바일 버전 (Kotlin)
  engine/                   분석 · 판단 · 휴지통 · 중복 찾기 (Android에 의존하지 않음, JVM에서 시험)
  app/                      Android 앱 (WebView 화면 + 기기 기능 연결)
    src/main/assets/web/    모바일 화면 (HTML · CSS · JS)
  devserver/                PC 브라우저에서 모바일 화면을 시험하는 개발용 서버
docs/screenshots/           README 화면 사진
```

## 알려진 한계

- PC 2.0에서 추가된 Windows 전용 기능(휴지통에서 되돌리기, 트레이, 프로그램 목록 · 제거)과 macOS 버전은 아직 실제 기기에서 충분히 시험하지 못했습니다.
- Android 버전의 엔진과 화면은 PC에서 시험했지만, 실제 휴대폰에서의 동작은 아직 넓게 확인하지 못했습니다. 문제가 있으면 Issues에 남겨 주세요.
- 판단 규칙은 널리 쓰이는 프로그램 · 앱 위주입니다. '미확인'으로 나오는 폴더는 내용을 직접 확인한 뒤 정리해 주세요.
