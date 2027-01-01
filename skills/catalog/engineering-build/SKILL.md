# 실패한 빌드 고치기

기록을 읽고 까닭을 찾아 고칩니다

1. 실패한 빌드의 기록을 읽고 처음 실패한 곳을 찾습니다.
2. 바뀐 코드와 견줘 까닭을 확인합니다. 코드 밖의 까닭(서비스 장애, 권한)이면 고치지 말고 알립니다.
3. 까닭만 고칩니다. 시험을 지우거나 건너뛰어 통과시키지 않습니다.
4. 새 풀 리퀘스트로 올리고 까닭, 고친 것, 확인한 것을 적습니다.
5. 병합과 배포는 사람이 합니다. 비밀 값을 글이나 기록에 남기지 않습니다.

---

# Fix a failed build

Reads the log, finds the cause and fixes it

1. Read the failed build’s log and find where it first failed.
2. Confirm the cause against the changed code. If it lies outside the code, such as an outage or a permission, report it instead of fixing it.
3. Fix the cause alone. Do not delete or skip a test to make the build pass.
4. Open a new pull request that says the cause, the fix and what you checked.
5. Leave merging and deploying to people. Never write secrets in messages or logs.
