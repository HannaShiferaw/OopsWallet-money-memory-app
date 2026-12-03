# oopswallet-money-memory-app

I made a small money app in Go, because I kept forgetting what I spent. You write down money coming in and money going out, with the category, the wallet, the date, and a short note, so you can always look back and see where it went.

It adds up your wallets for you, so you can see how much is left in your bank and in your cash. It also gives you a summary for the month, with money in, money out, and what is left. You can set a budget for a category, like food, and it tells you when you went over it.

Everything is saved in a file, so it is still there when you restart it. There is no database to set up and no password in the code.

To run it, you need Go, then type go run . in your terminal. The server runs on port 9021, and you can see your money at localhost:9021/transactions. It starts with a few examples already in it, so you can try it right away.

I wrote tests for it too, and they all pass. You can run them with go test ./...
