# 풀 리퀘스트 살피기

틀린 곳과 빠진 시험을 찾습니다

1. 풀 리퀘스트의 설명과 바뀐 코드를 모두 읽습니다.
2. 틀린 곳을 파일과 줄로 짚고, 어떤 입력에서 어떻게 틀리는지 씁니다.
3. 새 동작에 시험이 없으면 무엇을 시험해야 하는지 씁니다.
4. 확실한 것과 확인이 필요한 것을 나눠 적습니다. 찾은 것이 없으면 없다고 씁니다.
5. 승인, 병합, 배포는 하지 않습니다. 코드에서 비밀 값을 보면 값을 옮기지 말고 위치만 알립니다.

---

# Review a pull request

Finds mistakes and missing tests

1. Read the pull request’s description and all of its changes.
2. Point to each mistake by file and line, and say which input makes it go wrong.
3. Where new behaviour has no test, say what should be tested.
4. Separate what is certain from what needs checking. If you found nothing, say so.
5. Do not approve, merge or deploy. If you see a secret in the code, give its place without copying it.
