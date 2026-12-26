# Medi Queue Backend

Backend API สำหรับโปรเจกต์ Medi Queue พัฒนาด้วย Go และ Gin ปัจจุบันมี health-check endpoint สำหรับตรวจสอบว่าเซิร์ฟเวอร์ทำงานอยู่

## ความต้องการของระบบ

- Go 1.26.5 หรือใหม่กว่า

## เริ่มต้นใช้งาน

โคลนโปรเจกต์และเข้าไปยังโฟลเดอร์:

```bash
git clone <repository-url>
cd medi-queue-backend
```

### เชื่อมต่อ PostgreSQL บน Supabase

1. คัดลอก `.env.local.example` เป็น `.env.local` ที่โฟลเดอร์หลักของโปรเจกต์
2. ใน [Supabase Dashboard](https://supabase.com/dashboard) เปิดโปรเจกต์ เลือก **Connect** แล้วคัดลอก URI ของ **Session pooler** พอร์ต `5432` มาใส่ใน `DATABASE_URL`
3. แทนที่ตัวแปรรหัสผ่านด้วยรหัสผ่านฐานข้อมูลที่ผ่านการเข้ารหัสแบบ URL และใส่ `?sslmode=require` ท้าย URI หากมีพารามิเตอร์อื่นอยู่แล้วให้ใช้ `&sslmode=require`

Git ติดตามไฟล์ `.env` อยู่ ห้ามใส่รหัสผ่านในไฟล์นั้น ใช้ `.env.local` หรือกำหนด `DATABASE_URL` ผ่าน environment ของเซิร์ฟเวอร์โดยตรง

เมื่อกำหนด URL แล้ว API จะตรวจการเชื่อมต่อก่อนเปิดพอร์ต หากสำเร็จจะแสดง `PostgreSQL connected` หากเชื่อมต่อไม่ได้ API จะหยุดทำงาน หากไม่ได้กำหนด URL ยังใช้ API เดิมได้โดยไม่มีฐานข้อมูล

### Database migrations

รันจากโฟลเดอร์หลักโดยใช้ `DATABASE_URL` ของ Supabase Session pooler หรือ Direct connection

```bash
go run ./cmd/migrate up
go run ./cmd/migrate version
```

คำสั่ง `up` ใช้ไฟล์ใน `migrations/` และเก็บเวอร์ชันใน `medi_migrations.schema_migrations` แยกจากการเปิด API

**ระวัง** คำสั่ง `go run ./cmd/migrate down` ย้อนกลับหนึ่งเวอร์ชัน สำรองข้อมูลก่อนย้อนเวอร์ชัน

- ก่อนย้อนจากเวอร์ชัน 4 ตรวจว่า `SELECT count(*) FROM public.tenants WHERE deleted_at IS NOT NULL` ได้ 0 หากยังมีคลินิกที่ลบไว้ migration จะหยุดและอาจทิ้งสถานะ dirty เพื่อป้องกันคลินิกที่ลบไปแล้วกลับมาแสดงในเวอร์ชัน 3
- จากเวอร์ชัน 3 จะลบข้อมูลโปรไฟล์คลินิกที่เพิ่มและเวลาเปิดทำการ จากเวอร์ชัน 2 จะลบทั้ง 9 ตารางที่เพิ่มพร้อมข้อมูล และเปลี่ยน `users.role_id` กลับเป็น UUID จากเวอร์ชัน 1 จะลบตาราง `public.users` ด้วย

ก่อนเปลี่ยนระหว่างเวอร์ชัน 1 และ 2 ทั้งสองทิศทาง ให้ตรวจว่า `SELECT count(*) FROM public.users WHERE role_id IS NOT NULL` ได้ 0 หากมีการกำหนดบทบาทอยู่ ให้เตรียมแผนย้ายสิทธิ์ก่อน เพราะ migration จะหยุดและอาจทิ้งสถานะ dirty เพื่อป้องกันการสูญเสียสิทธิ์เดิม

### ผู้ใช้และบทบาทของแต่ละคลินิก

`users.id` และทุกคอลัมน์ `user_id` ที่อ้างอิงผู้ใช้เป็น UUID ตารางอื่นใช้ integer identity เป็นคีย์หลัก บทบาทเริ่มต้นใน `roles` แบ่งตามขอบเขตดังนี้

| ID | บทบาท | หน้าที่ | คอลัมน์ที่ใช้กำหนดสิทธิ์ |
|---|---|---|---|
| 1 | Super Admin | ดูแลแพลตฟอร์ม SaaS | `users.role_id` |
| 2 | Clinic Admin | เจ้าของหรือผู้ดูแลคลินิก | `tenant_members.role_id` |
| 3 | Staff / Receptionist | เจ้าหน้าที่รับนัดหมาย | `tenant_members.role_id` |
| 4 | Doctor / Dentist | แพทย์หรือทันตแพทย์ | `tenant_members.role_id` |
| 5 | Patient | ผู้ป่วย | `tenant_members.role_id` |

- `users.role_id` เป็นจำนวนเต็มที่อ้างถึง Super Admin หรือเป็น `NULL` เมื่อไม่มีสิทธิ์ระดับแพลตฟอร์ม การล็อกอินไม่สร้างสมาชิกคลินิกให้อัตโนมัติ
- `tenant_members` อนุญาตหนึ่งบทบาทต่อคู่คลินิกและผู้ใช้ ผู้ใช้คนเดียวอยู่ได้หลายคลินิก แต่ `doctors.user_id` ไม่ซ้ำทั้งตาราง จึงสร้างโปรไฟล์แพทย์ได้เพียงคลินิกเดียวต่อบัญชี
- `user_details` เก็บข้อมูลเพิ่มเติมได้หนึ่งรายการต่อผู้ใช้ ชื่อจาก Auth0 ยังอยู่ใน `users` และไม่ได้คัดลอกไป `user_details` อัตโนมัติ
- `patients` ใช้ HN ที่ไม่ซ้ำภายในคลินิก ผู้ป่วยยังไม่มีบัญชีได้ แต่ `appointments.user_id` ต้องอ้างถึงบัญชีผู้ใช้ และแพทย์ต้องอยู่ในคลินิกเดียวกับนัด
- `doctor_schedules` เก็บเวลาทำการแบบ `TIME` ส่วน `doctor_holidays` และ `appointments` ใช้ `TIMESTAMPTZ`
- เปิด RLS และถอนสิทธิ์ของ `anon` กับ `authenticated` ในตารางเหล่านี้ API ที่ใช้บัญชีฐานข้อมูลซึ่งข้าม RLS ได้ ต้องตรวจบทบาทและกรองคลินิกตามผู้ใช้ที่ล็อกอินทุกครั้ง

ทดสอบการย้าย schema ขึ้นและลงใน transaction ที่ rollback อัตโนมัติด้วย PowerShell

```powershell
$env:TEST_POSTGRES = '1'
go test -count=1 ./cmd/migrate
```

### รัน API

```bash
go mod download
go run ./cmd/api
```

เซิร์ฟเวอร์จะทำงานที่ `http://localhost:8080`

## API

### ผู้ใช้ที่ล็อกอินผ่าน Auth0

ให้ frontend ขอ access token สำหรับ `AUTH0_AUDIENCE` พร้อม scope `openid profile email` แล้วเรียก `GET /api/v1/me` หลังล็อกอิน โดยส่ง `Authorization: Bearer <access_token>`

ครั้งแรกที่พบ `sub` ใหม่ ระบบอ่าน `/userinfo` จาก Auth0 ตรวจว่า `sub` ตรงกัน แล้วสร้างผู้ใช้จาก `email`, `given_name` และ `family_name` ค่าที่ไม่มีและ `role_id` จะเป็น `null` ครั้งถัดไประบบอ่านข้อมูลจาก PostgreSQL โดยไม่เขียนทับโปรไฟล์เดิม ผลลัพธ์มี `authenticated`, `sub` และ `user`

หากไม่มี token หรือ token ไม่ถูกต้อง ระบบตอบ 401 หาก Auth0 ปฏิเสธการอ่านโปรไฟล์จะตอบ 403 หากตรวจโปรไฟล์ไม่ได้จะตอบ 502 และหากฐานข้อมูลไม่พร้อมจะตอบ 503

ทดสอบด้วย `api-tests.http` โดยตั้ง `AUTH0_ACCESS_TOKEN` ใน environment ของ HTTP client อย่าบันทึก token ลง Git

### สร้างคลินิก

ให้ Next.js ฝั่ง server ใช้ access token ของผู้ใช้เช่นเดียวกับการเรียก `/api/v1/me` แล้วส่ง JSON ตาม [ตัวอย่างข้อมูลคลินิก](cmd/api/testdata/clinic.json) ไปที่ `POST /api/v1/tenants` พร้อม `Content-Type: application/json` และ `Authorization: Bearer <access_token>`

- ต้องมีบัญชีที่ซิงก์จาก Auth0 แล้วและมี `users.role_id = 1` (Super Admin) ระบบกำหนดผู้สร้างเป็น Clinic Admin ใน `tenant_members` ของคลินิกใหม่โดยคงบทบาทระดับแพลตฟอร์มไว้ ไม่รับ `user_id`, `tenant_id` หรือ `role_id` จากผู้ส่ง
- ต้องระบุ `tenant_name` ที่ไม่ซ้ำ หากส่ง `clinic_code` ต้องไม่ว่างและไม่ซ้ำโดยไม่แยกตัวอักษรพิมพ์ใหญ่และเล็ก ค่าเริ่มต้นของ `timezone` คือ `Asia/Bangkok` และ `is_active` คือ `true`
- รับ `address` เป็น object และเก็บในคอลัมน์ของ `tenants` ให้ส่งเบอร์โทร เลขใบอนุญาต และรหัสไปรษณีย์เป็นข้อความเพื่อรักษาเลขศูนย์นำหน้า
- `opening_hours` เก็บใน `tenant_opening_hours` วันจันทร์คือ 1 ถึงวันอาทิตย์คือ 7 ส่งได้วันละหนึ่งรายการ วันเปิดต้องใช้เวลา `HH:MM` ในเขตเวลาของคลินิกและปิดหลังเวลาเปิดในวันเดียวกัน วันปิดให้ส่ง `is_open: false` และเวลาทั้งสองเป็น `null`
- เมื่อบันทึกครบทั้งสามตาราง API ตอบ `201 Created` พร้อมข้อมูลคลินิกที่ระดับบนสุด รวม `id`, `created_at`, `updated_at`, `role_id` และ `role_name` ใช้ URL ใน header `Location` เพื่อโหลดข้อมูลกลับด้วย `GET /api/v1/tenants/:tenant_id` ซึ่งต้องเป็น Clinic Admin ของคลินิกนั้น
- ข้อมูลไม่ถูกต้องตอบ 400 ไม่มี token หรือ token ผิดตอบ 401 สิทธิ์ไม่พอตอบ 403 ชื่อหรือรหัสซ้ำตอบ 409 หากบันทึกไม่สำเร็จจะ rollback และตอบ 503

### คลินิกของผู้ใช้

หลังเรียก `GET /api/v1/me` ให้ส่ง Bearer token เดิมกับทั้งสองเส้นทาง

| เส้นทาง | ผลลัพธ์ |
|---|---|
| `GET /api/v1/tenants` | รายการคลินิกที่เป็นสมาชิกในฟิลด์ `tenants` หากไม่มีสมาชิกจะแสดง `{"tenants":[]}` |
| `GET /api/v1/tenants/:tenant_id/me` | ข้อมูลสมาชิกของตัวเองในคลินิกที่เลือก ประกอบด้วย `tenant_id`, `tenant_name`, `user_id`, `role_id` และ `role_name` |
| `GET /api/v1/tenants/:tenant_id` | Clinic Admin อ่านโปรไฟล์พร้อมที่อยู่และเวลาเปิดทำการ |
| `PATCH /api/v1/tenants/:tenant_id` | Clinic Admin แก้ไขบางฟิลด์ สำเร็จได้ 200 และ JSON รูปแบบเดียวกับ GET รายละเอียด |
| `DELETE /api/v1/tenants/:tenant_id` | ผู้ที่เป็นทั้ง Super Admin และ Clinic Admin ของคลินิกนั้นลบได้ สำเร็จได้ 204 โดยไม่มี body |

เส้นทางเหล่านี้ไม่สร้างสมาชิกให้ผู้ใช้ แม้แต่ Super Admin ก็ต้องมีสมาชิกในคลินิกนั้น หาก ID ไม่ใช่จำนวนเต็มบวกในช่วงของ PostgreSQL integer ระบบตอบ 400 หากไม่ได้เป็นสมาชิกหรือไม่มีคลินิกนั้น ระบบตอบ 403

### การแก้ไขและลบคลินิก

ให้ frontend ส่งเฉพาะฟิลด์ที่ต้องการแก้ไขด้วย `PATCH` และ `Content-Type: application/json` ตัวอย่างใน [api-tests.http](api-tests.http)

- แก้ไข `tenant_name`, `description`, `phone_number`, `email`, `logo_url`, `note`, `address` และ `opening_hours` ได้ ฟิลด์ที่ไม่ได้ส่งจะคงค่าเดิม ส่ง `null` เพื่อล้างค่าในช่องที่อนุญาต เช่น `email` หรือ `address.latitude`
- ส่งเฉพาะช่องที่เปลี่ยนใน `address` ได้ ส่วน `opening_hours` ส่งเฉพาะวันที่ต้องการแก้ไข โดยระบุข้อมูลให้ครบสำหรับวันนั้น การแก้โปรไฟล์และตารางเวลาทำใน transaction เดียวกัน
- `is_active` ต้องมีสิทธิ์ Super Admin เพิ่มด้วย เมื่อปิดใช้งานชั่วคราว คลินิกยังอยู่ในรายการและเปิดใหม่ได้ด้วย `{"is_active":true}`
- ห้ามส่ง `clinic_code`, `license_number`, `clinic_type`, `timezone`, ID, บทบาท หรือฟิลด์อื่นนอกเหนือจากที่อนุญาต ระบบตอบ 400 ทั้งคำขอหากมีฟิลด์ต้องห้าม และตอบ 409 หากชื่อซ้ำ
- `DELETE` บันทึก `deleted_at`, `deleted_by` และตั้ง `is_active=false` โดยเก็บข้อมูลสมาชิก ผู้ป่วย และนัดหมายไว้ ไม่ยกเลิกนัดอัตโนมัติ คลินิกจะหายจากรายการและเส้นทางรายคลินิกตอบ 403 ชื่อและรหัสเดิมยังถูกจองไว้ ไม่มีเส้นทางกู้คืนผ่าน API

**สำหรับผู้พัฒนา** ให้วางเส้นทางของคลินิกไว้ในกลุ่ม `clinic` ใน `cmd/api/tenants.go` เพื่อให้ Auth0 และ `RequireTenant` ตรวจสิทธิ์ก่อนเข้า handler ใช้ `middleware.RequireTenantRole(models.RoleClinicAdmin)` สำหรับเส้นทางที่จำกัดเฉพาะผู้ดูแลคลินิก

อ่านสมาชิกจาก `member, ok := middleware.CurrentMembership(c)` และหยุดทำงานหาก `!ok` การตรวจสมาชิกไม่เพิ่มเงื่อนไขใน SQL ให้อัตโนมัติ

- ตารางที่มี `tenant_id` ใช้ `db.Scopes(member.Scope)` เมื่ออ่าน แก้ไข หรือลบข้อมูล
- ตาราง `doctor_schedules` และ `doctor_holidays` ใช้ `db.Scopes(member.DoctorScope)` เพื่อกรองผ่านแพทย์
- เมื่อสร้างข้อมูล ให้ใช้ `member.TenantID` จากสมาชิกที่ตรวจสอบแล้ว และตรวจว่า ID ที่อ้างอิงอยู่ในคลินิกเดียวกัน

### Health check

```http
GET /healthz
```

ตัวอย่างเรียกใช้งาน:

```bash
curl http://localhost:8080/healthz
```

ผลลัพธ์เมื่อเซิร์ฟเวอร์ทำงานปกติ:

```json
{
  "status": "ok"
}
```

## ทดสอบและ build

รันทดสอบทั่วไป

```bash
go test ./...
```

สำหรับการทดสอบ PostgreSQL ให้ตั้ง `$env:TEST_POSTGRES = '1'` ใน PowerShell แล้วรัน `go test -count=1 ./...` การทดสอบคลินิกสร้าง schema แยกใน transaction และ rollback หลังทดสอบ โดยจำลองตัวตนที่ผ่าน Auth0 แล้ว

Build โปรแกรม:

```bash
go build -o medi-queue-backend.exe ./cmd/api
```

## โครงสร้างโปรเจกต์

```text
.
├── cmd/
│   └── api/
│       └── main.go   # จุดเริ่มต้นของ API server
├── api-tests.http    # ตัวอย่าง health-check request
├── go.mod
└── go.sum
```

## หมายเหตุ

- เซิร์ฟเวอร์ใช้พอร์ต `8080`
- `gin.Default()` เปิดใช้งาน Gin Logger และ Recovery middleware
- ค่าจาก environment มีลำดับความสำคัญสูงสุด ตามด้วย `.env.local` และ `.env`
