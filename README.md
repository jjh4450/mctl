# mctl

AWS EC2 위에서 Docker(`itzg/minecraft-server`)로 돌아가는 마인크래프트 서버를 메뉴로 관리하는 TUI 입니다.
명령어를 몰라도 화살표와 Enter 만으로 서버를 켜고 끄고, 접속자를 보고, 공지를 보내고, 서버 명령을 실행할 수 있습니다.
실행 명령은 `mctl` 입니다.

서버는 인스턴스의 `Name` 태그로 찾습니다. 계정 ID 나 서버 주소는 프로그램에 들어 있지 않고, 로그인한 AWS 계정에서 조회합니다.

## 필요한 것

- AWS CLI v2: 없으면 실행 시 설치 링크를 출력하고 종료합니다.
- [Session Manager 플러그인](https://docs.aws.amazon.com/systems-manager/latest/userguide/session-manager-working-with-install-plugin.html): 서버 켜기와 끄기를 뺀 모든 메뉴에 필요합니다. 없으면 그 메뉴를 고를 때 설치 링크를 보여 줍니다.

| 운영체제 | AWS CLI v2 | Session Manager 플러그인 |
| --- | --- | --- |
| Windows | [설치 안내](https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html) | [설치 안내](https://docs.aws.amazon.com/systems-manager/latest/userguide/install-plugin-windows.html) |
| macOS | [설치 안내](https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html) | [설치 안내](https://docs.aws.amazon.com/systems-manager/latest/userguide/install-plugin-macos-overview.html) |
| Linux | [설치 안내](https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html) | [설치 안내](https://docs.aws.amazon.com/systems-manager/latest/userguide/install-plugin-linux-overview.html) |

## 설치, 업데이트, 삭제

패키지 매니저를 쓰는 방법을 권장합니다. 업데이트와 삭제를 패키지 매니저가 처리합니다.

### Linux/macOS: Homebrew

brew install: [link](https://brew.sh/)

```shell
# 설치
brew tap jjh4450/mctl https://github.com/jjh4450/mctl
brew trust --cask jjh4450/mctl/mctl
brew install --cask jjh4450/mctl/mctl

# 업데이트
brew update
brew upgrade --cask jjh4450/mctl/mctl

# 삭제
brew uninstall --cask jjh4450/mctl/mctl
brew untrust --cask jjh4450/mctl/mctl
brew untap jjh4450/mctl
```

Homebrew 는 공식 tap 이 아닌 cask 를 `brew trust` 로 신뢰하기 전에는 불러오지 않습니다.
항상 `jjh4450/mctl/` 을 붙인 전체 이름을 사용합니다.

macOS 에서 서명되지 않은 바이너리라는 이유로 실행이 막히면 격리 속성을 제거합니다.

```shell
xattr -d com.apple.quarantine "$(which mctl)"
```

### Windows: Scoop

```powershell
# 설치
scoop bucket add mctl https://github.com/jjh4450/mctl
scoop install mctl

# 업데이트
scoop update
scoop update mctl

# 삭제
scoop uninstall mctl
scoop bucket rm mctl
```

### 설치 스크립트: 패키지 매니저를 쓰지 않는 경우

최신 릴리스를 내려받아 체크섬을 확인하고 설치합니다. `VERSION` 환경 변수로 버전을, `INSTALL_DIR` 로 설치 위치를 바꿀 수 있습니다.

Linux, macOS 는 `~/.local/bin` 에 설치합니다. PATH 에 없으면 사용하는 셸에 맞는 `export PATH` 추가 명령을 출력하며, 셸 설정 파일은 직접 수정하지 않습니다.

```shell
# 설치와 업데이트: 같은 명령을 다시 실행하면 최신 버전으로 바뀝니다
curl -fsSL https://github.com/jjh4450/mctl/releases/latest/download/install.sh | sh

# 삭제: PATH 에 추가한 export 줄이 있으면 셸 설정 파일에서 직접 지웁니다
rm ~/.local/bin/mctl
```

Windows 는 `%LOCALAPPDATA%\mctl` 에 설치하고 사용자 PATH 에 추가합니다.

```powershell
# 설치와 업데이트: 같은 명령을 다시 실행하면 최신 버전으로 바뀝니다
irm https://github.com/jjh4450/mctl/releases/latest/download/install.ps1 | iex

# 삭제: 설치 폴더와 사용자 PATH 항목을 함께 지웁니다
$dir = "$env:LOCALAPPDATA\mctl"
Remove-Item -Recurse -Force $dir
$paths = [Environment]::GetEnvironmentVariable('Path', 'User') -split ';' | Where-Object { $_ -and $_ -ne $dir }
[Environment]::SetEnvironmentVariable('Path', ($paths -join ';'), 'User')
```

### 내려받은 파일 검증

[Releases](https://github.com/jjh4450/mctl/releases) 에서 직접 내려받은 파일은 같은 릴리스의 `checksums.txt` 로 해시를 확인할 수 있습니다.
릴리스 파일은 GitHub Actions 에서 빌드되며 빌드 출처 증명이 함께 발급됩니다.

```shell
gh attestation verify <내려받은 파일> --repo jjh4450/mctl
```

## 실행

```shell
mctl
```

화면 제목 옆에 설치된 버전이 표시됩니다. `mctl --version` 으로도 볼 수 있습니다.
새 버전이 있으면 시작할 때 업데이트할지 묻고, 설치한 방법(Homebrew, Scoop, 설치 스크립트)에 맞는 위의 업데이트 명령을 대신 실행합니다. 설치 방법은 실행 파일이 있는 폴더로 알아냅니다.

1. AWS 프로필을 고릅니다. 목록에 없으면 직접 입력합니다. 직접 입력할 때는 영어, 숫자, `-`, `_`, `.` 만 쓸 수 있습니다. `AWS_PROFILE` 이 설정돼 있으면 이 단계를 건너뜁니다.
2. 로그인이 없거나 만료됐으면 `aws login` 을 대신 실행합니다. 브라우저의 계정 선택 화면에서 서버가 있는 계정과 역할을 고릅니다. 메뉴를 쓰는 도중에 만료돼도 같은 방식으로 다시 로그인합니다.
3. 서버 상태와 접속 주소가 나오고, 상태에 맞는 메뉴가 뜹니다.

| 서버 상태 | 메뉴 |
| --- | --- |
| 켜져 있음 | 서버 상태 확인, 접속 중인 사람 보기, 공지 보내기, 관리자 권한 주기, 관리자 권한 빼기, 서버 명령 실행, 서버 기록 보기, 서버 설정 바꾸기, 서버 재시작, 서버 끄기, 고급 메뉴 |
| 꺼져 있음 | 서버 켜기, 서버 설정 바꾸기 |
| 켜는 중, 끄는 중 | 몇 초마다 자동으로 다시 확인 |

"서버 명령 실행"은 입력한 내용을 그대로 서버 콘솔에 넘깁니다. 바닐라 명령과 모드가 추가한 명령을 가리지 않고 모두 쓸 수 있고, 맨 앞의 `/` 는 빼도 됩니다. 콘솔에서 실행되므로 `@s` 처럼 "명령을 친 플레이어"를 가리키는 인자는 대상 닉네임으로 바꿔 써야 합니다.

"서버 설정 바꾸기"는 서버 인스턴스의 `ConfigUrl` 태그에 적힌 주소를 웹 브라우저로 열고, 설정을 고쳐 반영하는 순서를 보여 줍니다. `https://github.com/` 으로 시작하는 주소만 엽니다. 태그가 없으면 주소가 등록돼 있지 않다고 안내합니다.

"서버 재시작"과 "서버 끄기"는 먼저 게임 채팅창에 곧 꺼진다는 공지를 띄우고 10초 뒤에 진행합니다. 게임 서버가 떠 있지 않거나 Session Manager 플러그인이 없어 공지를 보내지 못하면 기다리지 않고 바로 진행합니다.

고급 메뉴에는 서버 콘솔, 서버 컴퓨터 접속(셸), 설치 기록 보기가 있습니다.

## 명령줄에서 쓰기

명령을 붙여 실행하면 메뉴를 열지 않고 그 일만 하고 끝납니다. 스크립트나 터미널 화면이 없는 곳에서 씁니다.

```shell
mctl status --profile <프로필>
```

| 명령 | 하는 일 |
| --- | --- |
| `mctl status` | 서버 상태, 접속 주소, 게임 서버가 준비됐는지 보기 |
| `mctl start [--wait]` | 서버 켜기. `--wait` 는 인스턴스가 켜질 때까지 기다립니다 |
| `mctl stop [--yes]` | 공지하고 10초 뒤에 서버 끄기 |
| `mctl restart [--yes]` | 공지하고 10초 뒤에 게임 서버 재시작 |
| `mctl who` | 접속 중인 사람 보기 |
| `mctl say <글>` | 공지 보내기 |
| `mctl op <닉네임>`, `mctl deop <닉네임>` | 관리자 권한 주기, 빼기 |
| `mctl cmd <서버 명령>` | 서버 명령 실행. 예: `mctl cmd whitelist add 닉네임` |
| `mctl logs [-n 줄수]` | 서버 기록 보기 (기본 200줄) |
| `mctl bootlog [-n 줄수]` | 설치 기록 보기 (기본 80줄) |
| `mctl help` | 사용법 보기 |

- 프로필은 `--profile` 로 정하고, 없으면 `AWS_PROFILE` 을 씁니다.
- 옵션은 명령 이름 바로 뒤에 씁니다. `say` 와 `cmd` 는 그 뒤의 글을 모두 그대로 보냅니다. 따옴표나 `$`, `;`, `@e[...]` 같은 글자가 들어가면 셸이 바꾸지 않도록 전체를 작은따옴표로 감쌉니다.
- `stop` 과 `restart` 는 진행할지 묻습니다. 입력을 받을 수 없는 곳에서는 `--yes` 를 붙여야 진행합니다.
- 로그인은 대신 하지 않습니다. 로그인이 없거나 만료됐으면 실행할 `aws login` 명령을 알려 주고 끝납니다.
- 새 버전이 있어도 업데이트를 묻지 않습니다.
- 결과는 표준 출력으로, 진행 상황과 오류는 표준 오류로 나옵니다. 종료 코드는 성공 0, 실패 1, 잘못 쓴 명령 2 입니다.

## 서버 쪽 조건

- 인스턴스에 `Name` 태그(기본값 `mc-server`)가 붙어 있고 SSM 에이전트가 동작해야 합니다.
- 마인크래프트 서버는 `mc` 라는 이름의 Docker 컨테이너로 떠 있어야 하고, 컨테이너 안에 `rcon-cli` 가 있어야 합니다(`itzg/minecraft-server` 이미지 기본 구성).
- 서버 상태 확인과 재시작은 인스턴스의 systemd 서비스 `mc.service` 를 사용합니다.
- 메뉴 명령은 세션 사용자(`ssm-user`)가 비밀번호 없이 `sudo` 를 쓸 수 있어야 합니다. Amazon Linux 는 기본으로 그렇게 되어 있습니다.

## 권한

로그인한 역할에 아래 권한이 있어야 합니다. 권한이 없으면 해당 동작에서 오류가 표시됩니다.

- 조회: `ec2:DescribeInstances`
- 켜고 끄기: 대상 인스턴스에 `ec2:StartInstances`, `ec2:StopInstances`
- 메뉴 명령, 콘솔, 셸: 대상 인스턴스와 문서 `AWS-StartNonInteractiveCommand`, `AWS-StartInteractiveCommand`, `SSM-SessionManagerRunShell` 에 `ssm:StartSession`, 자기 세션에 `ssm:TerminateSession`

메뉴 명령은 Run Command(`ssm:SendCommand`)를 쓰지 않습니다. AWS Settings 의 프로젝트로 만든 계정에서 Run Command 는 관리자 권한으로도 `AccessDenied` 로 끝나고 세션은 허용되는 것을 확인했기 때문입니다. 조직 정책 때문으로 보이지만 정책 내용은 확인하지 못했습니다.

## 설정

환경 변수로 기본값을 바꿀 수 있습니다.

| 변수 | 기본값 | 뜻 |
| --- | --- | --- |
| `MC_REGION` | `ap-northeast-2` | 서버가 있는 리전 |
| `MC_LOGIN_REGION` | `MC_REGION` 과 같음 | `aws login` 에 쓰는 로그인 리전 |
| `MC_SERVER_NAME` | `mc-server` | 서버 인스턴스의 Name 태그 |
| `MC_LOGIN_REMOTE` | 없음 | 값을 주면 브라우저에 뜬 코드를 붙여 넣는 방식으로 로그인합니다. WSL 에서는 자동으로 이 방식을 씁니다 |

## 개발

```shell
go run .
go test ./...
```

`main` 에 Go 코드나 배포 설정이 올라가면 커밋 메시지(`feat:`, `fix:` 등)에 따라 버전 태그가 붙고 릴리스가 만들어집니다.
